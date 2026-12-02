package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"runtime/debug"
	"sort"
	"syscall"
	"time"

	"github.com/1mb-dev/gowsay/v3/api"
	"github.com/1mb-dev/gowsay/v3/cow"
	"github.com/1mb-dev/gowsay/v3/web"
)

var version = "devel"

// resolveVersion prefers the ldflags-stamped build, then the module version
// go install records, then the default. Only the first is set by Homebrew and
// make build.
func resolveVersion(stamped string, bi *debug.BuildInfo) string {
	if stamped != "" && stamped != "devel" {
		return stamped
	}
	if bi != nil && bi.Main.Version != "" && bi.Main.Version != "(devel)" {
		return bi.Main.Version
	}
	return stamped
}

// stdinMaxLine bounds one stdin line. Per line and local-only; the HTTP
// endpoints cap a whole body at 64 KiB. Total stdin is not capped.
const stdinMaxLine = 1 << 20

func main() {
	bi, _ := debug.ReadBuildInfo()
	version = resolveVersion(version, bi)

	// Check if first argument is "serve"
	if len(os.Args) > 1 && os.Args[1] == "serve" {
		runServer()
		return
	}

	// Run CLI mode
	os.Exit(runCLI(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

func runCLI(args []string, stdin *os.File, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("gowsay", flag.ContinueOnError)
	fs.SetOutput(stderr)

	// Define CLI flags
	var (
		cowName = fs.String("c", "default", "Cow name to use")
		mood    = fs.String("m", "", "Mood (borg, dead, greedy, paranoid, stoned, tired, wired, young)")
		think   = fs.Bool("t", false, "Think instead of say")
		list    = fs.Bool("l", false, "List available cows and moods")
		random  = fs.Bool("r", false, "Random cow and mood")
		columns = fs.Int("w", 40, "Column width for text wrapping")
		showVer = fs.Bool("v", false, "Show version")
	)

	fs.Usage = func() {
		writef(stderr, "gowsay %s - cowsay implementation in Go\n\n", version)
		writef(stderr, "Usage:\n")
		writef(stderr, "  gowsay [options] [message...]\n")
		writef(stderr, "  echo \"message\" | gowsay [options]\n")
		writef(stderr, "  gowsay serve                    Start HTTP server\n\n")
		writef(stderr, "Options:\n")
		fs.PrintDefaults()
	}

	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}

	// Show version
	if *showVer {
		writef(stdout, "gowsay %s\n", version)
		return 0
	}

	// List cows and moods
	if *list {
		cows := cow.List()
		sort.Strings(cows)
		writef(stdout, "Available cows:\n")
		for _, c := range cows {
			writef(stdout, "  %s\n", c)
		}
		writef(stdout, "\nAvailable moods:\n")
		moods := cow.ListMoods()
		sort.Strings(moods)
		for _, m := range moods {
			writef(stdout, "  %s\n", m)
		}
		return 0
	}

	// Get message text
	text := fs.Args()

	if len(text) == 0 {
		// Read from stdin
		var err error
		text, err = readStdin(stdin)
		if err != nil {
			writef(stderr, "Error reading stdin: %v\n", err)
			return 1
		}
		if len(text) == 0 {
			fs.Usage()
			return 1
		}
	}

	// Apply random if requested
	if *random {
		*cowName = cow.RandomCow()
		*mood = cow.RandomMood()
	}

	// Validate cow exists
	if !cow.Exists(*cowName) {
		writef(stderr, "Error: cow '%s' not found\n", *cowName)
		return 1
	}

	// Validate mood if specified
	if *mood != "" && !cow.MoodExists(*mood) {
		writef(stderr, "Error: mood '%s' not found\n", *mood)
		return 1
	}

	// Determine action
	action := cow.ActionSay
	if *think {
		action = cow.ActionThink
	}

	// Render and output
	writef(stdout, "%s", cow.Render(text, *cowName, *mood, action, *columns))
	return 0
}

// The discarded write error is deliberate: writing to stdout or stderr has no
// recovery path.
func writef(w io.Writer, format string, args ...any) {
	_, _ = fmt.Fprintf(w, format, args...)
}

// A terminal (character device) yields nil, nil, not an error, so the caller
// prints usage instead of blocking on input.
func readStdin(f *os.File) ([]string, error) {
	stat, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if stat.Mode()&os.ModeCharDevice != 0 {
		return nil, nil
	}

	var lines []string
	scanner := bufio.NewScanner(f)
	// The buffer holds the line plus its delimiter; CRLF is two bytes, so the
	// scanner gets two bytes of headroom and the length check keeps the
	// content cap exact for either ending.
	scanner.Buffer(make([]byte, 0, 64<<10), stdinMaxLine+2)
	for scanner.Scan() {
		line := scanner.Text()
		if len(line) > stdinMaxLine {
			return nil, fmt.Errorf("line exceeds %d bytes", stdinMaxLine)
		}
		lines = append(lines, line)
	}
	if err := scanner.Err(); err != nil {
		if errors.Is(err, bufio.ErrTooLong) {
			return nil, fmt.Errorf("line exceeds %d bytes", stdinMaxLine)
		}
		return nil, err
	}
	return lines, nil
}

func runServer() {
	// Setup structured logging
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	}))
	slog.SetDefault(logger)

	m := api.NewModule()
	if m.SayStatus() == "disabled" {
		slog.Warn("/say disabled: SLACK_SIGNING_SECRET is not set")
	} else {
		slog.Info("/say auth", "mode", "slack-signature")
	}
	if !m.PublicURLSet() {
		slog.Warn("page omits canonical and Open Graph tags: GOWSAY_PUBLIC_URL is unset or invalid")
	}

	mux := routes(m)

	fmt.Println(api.GetBanner(version, m.SayStatus()))
	slog.Info("routes registered")

	// Get port from environment or use default
	port := os.Getenv("PORT")
	if port == "" {
		port = "9000"
	}

	server := newServer(":"+port, mux)

	// Channel to listen for interrupt signals
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)

	// Start server in goroutine
	go func() {
		slog.Info("starting server", "port", port)
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			slog.Error("server error", "error", err)
			os.Exit(1)
		}
	}()

	// Wait for interrupt signal
	<-stop
	slog.Info("shutting down server...")

	// Graceful shutdown with timeout
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := server.Shutdown(ctx); err != nil {
		slog.Error("server shutdown error", "error", err)
		os.Exit(1)
	}

	slog.Info("server stopped")
}

// newServer caps the request line and headers at 64 KiB; Go's default is
// 1 MiB. A page message (8 KiB) percent-encodes to at most 24 KiB.
func newServer(addr string, h http.Handler) *http.Server {
	return &http.Server{
		Addr:           addr,
		Handler:        h,
		ReadTimeout:    15 * time.Second,
		WriteTimeout:   15 * time.Second,
		IdleTimeout:    60 * time.Second,
		MaxHeaderBytes: 64 << 10,
	}
}

// The one route table: the server serves it and tests register it, so the two
// cannot drift.
func routes(m *api.Module) *http.ServeMux {
	mux := http.NewServeMux()

	// Slack endpoint (server-to-server; signature-verified). The method is part
	// of the pattern, so the mux answers other methods with 405 and an Allow
	// header itself.
	mux.HandleFunc("POST /say", m.Gowsay)

	// API endpoints
	mux.HandleFunc("/api/moo", api.CORS(m.APIMoo))
	mux.HandleFunc("/api/cows", api.CORS(m.APICows))
	mux.HandleFunc("/api/moods", api.CORS(m.APIMoods))
	mux.HandleFunc("/health", api.CORS(api.Health(version, m.SayStatus())))

	// Web UI - server-rendered at the exact root. The {$} keeps unknown paths
	// 404ing instead of returning the page, which a catch-all silently did.
	mux.HandleFunc("GET /{$}", m.Page())

	// Site assets - exact routes for the published set: icons, manifest and the
	// Open Graph card. The browser fetches these lazily; everything the first
	// paint needs is still in the page response.
	for _, name := range web.AssetNames() {
		mux.HandleFunc("GET /"+name, m.Asset(name))
	}

	return mux
}
