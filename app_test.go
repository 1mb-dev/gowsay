package main

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime/debug"
	"sort"
	"strings"
	"testing"

	"github.com/1mb-dev/gowsay/v3/cow"
)

// devNull is a character device, so readStdin treats it as a terminal.
func devNull(t *testing.T) *os.File {
	t.Helper()
	f, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = f.Close() })
	return f
}

// fileWith returns a regular file, not a character device, so readStdin reads
// it as piped input.
func fileWith(t *testing.T, content []byte) *os.File {
	t.Helper()
	path := filepath.Join(t.TempDir(), "stdin")
	if err := os.WriteFile(path, content, 0o600); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = f.Close() })
	return f
}

// devZero is a character device that would supply an endless line if read.
func devZero(t *testing.T) *os.File {
	t.Helper()
	f, err := os.Open("/dev/zero")
	if err != nil {
		t.Skipf("no /dev/zero: %v", err)
	}
	t.Cleanup(func() { _ = f.Close() })
	return f
}

// closedFile is a file whose Stat fails.
func closedFile(t *testing.T) *os.File {
	t.Helper()
	f := devNull(t)
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	return f
}

func TestRunCLI(t *testing.T) {
	tests := []struct {
		name      string
		args      []string
		stdin     func(*testing.T) *os.File
		code      int
		outExact  string
		outHas    []string
		outNot    []string
		outEmpty  bool
		errHas    []string
		errPrefix string
	}{
		{
			name:   "args render",
			args:   []string{"hello"},
			outHas: []string{"hello"},
		},
		{
			name:   "think flag",
			args:   []string{"-t", "hi"},
			outHas: []string{"( hi )"},
		},
		{
			name:     "cow flag",
			args:     []string{"-c", "dragon", "hi"},
			outExact: cow.Render([]string{"hi"}, "dragon", "", cow.ActionSay, 40),
		},
		{
			name:     "mood flag",
			args:     []string{"-m", "borg", "hi"},
			outExact: cow.Render([]string{"hi"}, "default", "borg", cow.ActionSay, 40),
		},
		{
			name:     "column width",
			args:     []string{"-w", "10", "the quick brown fox"},
			outExact: cow.Render([]string{"the quick brown fox"}, "default", "", cow.ActionSay, 10),
		},
		{
			name:     "version",
			args:     []string{"-v"},
			outExact: "gowsay devel\n",
		},
		{
			name:   "list",
			args:   []string{"-l"},
			outHas: []string{"Available cows:", "\n\nAvailable moods:\n"},
		},
		{
			name:     "unknown cow",
			args:     []string{"-c", "nonexistent", "hi"},
			code:     1,
			outEmpty: true,
			errHas:   []string{"Error: cow 'nonexistent' not found"},
		},
		{
			name:     "unknown mood",
			args:     []string{"-m", "nope", "hi"},
			code:     1,
			outEmpty: true,
			errHas:   []string{"Error: mood 'nope' not found"},
		},
		{
			name:     "no message on a terminal",
			code:     1,
			outEmpty: true,
			errHas:   []string{"Usage:"},
		},
		{
			name:     "empty piped stdin",
			stdin:    func(t *testing.T) *os.File { return fileWith(t, nil) },
			code:     1,
			outEmpty: true,
			errHas:   []string{"Usage:"},
		},
		{
			name:   "piped message",
			stdin:  func(t *testing.T) *os.File { return fileWith(t, []byte("hello\nworld\n")) },
			outHas: []string{"hello", "world"},
		},
		{
			name:   "args win over stdin",
			args:   []string{"hi"},
			stdin:  func(t *testing.T) *os.File { return fileWith(t, []byte("piped\n")) },
			outHas: []string{"hi"},
			outNot: []string{"piped"},
		},
		{
			// Flag parsing stops at the first non-flag argument, so "-t" is
			// message text here.
			name:   "flag parsing stops at first argument",
			args:   []string{"hi", "-t"},
			outHas: []string{"hi", "-t"},
		},
		{
			name:     "undefined flag",
			args:     []string{"-z"},
			code:     2,
			outEmpty: true,
			errHas:   []string{"flag provided but not defined: -z", "Usage:"},
		},
		{
			name:     "help",
			args:     []string{"-h"},
			outEmpty: true,
			errHas:   []string{"Usage:"},
		},
		{
			name:      "oversized stdin line",
			stdin:     func(t *testing.T) *os.File { return fileWith(t, []byte(strings.Repeat("a", 2<<20))) },
			code:      1,
			outEmpty:  true,
			errPrefix: "Error reading stdin:",
			errHas:    []string{"line exceeds"},
		},
		{
			name:      "unreadable stdin",
			stdin:     closedFile,
			code:      1,
			outEmpty:  true,
			errPrefix: "Error reading stdin:",
		},
		{
			name:   "random does not assert a name",
			args:   []string{"-r", "hi"},
			outHas: []string{"hi"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in := devNull(t)
			if tt.stdin != nil {
				in = tt.stdin(t)
			}
			var out, errOut bytes.Buffer

			code := runCLI(tt.args, in, &out, &errOut)

			if code != tt.code {
				t.Errorf("exit code = %d, want %d (stderr: %q)", code, tt.code, errOut.String())
			}
			stdout := out.String()
			stderr := errOut.String()

			if tt.outExact != "" && stdout != tt.outExact {
				t.Errorf("stdout = %q, want %q", stdout, tt.outExact)
			}
			for _, want := range tt.outHas {
				if !strings.Contains(stdout, want) {
					t.Errorf("stdout missing %q: %q", want, stdout)
				}
			}
			for _, not := range tt.outNot {
				if strings.Contains(stdout, not) {
					t.Errorf("stdout contains %q: %q", not, stdout)
				}
			}
			if tt.outEmpty && stdout != "" {
				t.Errorf("stdout = %q, want empty", stdout)
			}
			if tt.errPrefix != "" && !strings.HasPrefix(stderr, tt.errPrefix) {
				t.Errorf("stderr = %q, want prefix %q", stderr, tt.errPrefix)
			}
			for _, want := range tt.errHas {
				if !strings.Contains(stderr, want) {
					t.Errorf("stderr missing %q: %q", want, stderr)
				}
			}
		})
	}
}

func TestRunCLIListIsSorted(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := runCLI([]string{"-l"}, devNull(t), &out, &errOut); code != 0 {
		t.Fatalf("exit code = %d, stderr: %q", code, errOut.String())
	}

	want := cow.List()
	sort.Strings(want)
	header := "Available cows:\n"
	sep := "\n\nAvailable moods:\n"
	listing := out.String()
	if !strings.HasPrefix(listing, header) {
		t.Fatalf("stdout does not start with %q: %q", header, listing)
	}
	rest := strings.TrimPrefix(listing, header)
	i := strings.Index(rest, sep)
	if i < 0 {
		t.Fatalf("stdout has no moods section: %q", listing)
	}

	var got []string
	for line := range strings.SplitSeq(rest[:i], "\n") {
		if line != "" {
			got = append(got, strings.TrimPrefix(line, "  "))
		}
	}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("cow listing = %v, want sorted %v", got, want)
	}

	moods := cow.ListMoods()
	sort.Strings(moods)
	moodSection := rest[i+len(sep):]
	for _, mood := range moods {
		if !strings.Contains(moodSection, "  "+mood+"\n") {
			t.Errorf("mood listing missing %q: %q", mood, moodSection)
		}
	}
}

func TestReadStdin(t *testing.T) {
	t.Run("character device is not read", func(t *testing.T) {
		lines, err := readStdin(devZero(t))
		if err != nil {
			t.Fatalf("readStdin(/dev/zero) error = %v", err)
		}
		if lines != nil {
			t.Errorf("readStdin(/dev/zero) = %v, want nil", lines)
		}
	})

	t.Run("empty pipe", func(t *testing.T) {
		lines, err := readStdin(fileWith(t, nil))
		if err != nil {
			t.Fatalf("readStdin(empty) error = %v", err)
		}
		if len(lines) != 0 {
			t.Errorf("readStdin(empty) = %v, want no lines", lines)
		}
	})

	t.Run("lines without trailing empty", func(t *testing.T) {
		lines, err := readStdin(fileWith(t, []byte("a\nb\n")))
		if err != nil {
			t.Fatalf("readStdin error = %v", err)
		}
		if want := []string{"a", "b"}; strings.Join(lines, ",") != strings.Join(want, ",") {
			t.Errorf("readStdin = %v, want %v", lines, want)
		}
	})

	t.Run("70 KiB line renders", func(t *testing.T) {
		lines, err := readStdin(fileWith(t, []byte(strings.Repeat("a", 70<<10)+"\n")))
		if err != nil {
			t.Fatalf("readStdin(70 KiB) error = %v", err)
		}
		if len(lines) != 1 {
			t.Fatalf("readStdin(70 KiB) returned %d lines, want 1", len(lines))
		}
		if len(lines[0]) != 70<<10 {
			t.Errorf("readStdin(70 KiB) line = %d bytes, want %d", len(lines[0]), 70<<10)
		}
	})

	t.Run("exactly 1 MiB line renders", func(t *testing.T) {
		lines, err := readStdin(fileWith(t, []byte(strings.Repeat("a", stdinMaxLine)+"\n")))
		if err != nil {
			t.Fatalf("readStdin(1 MiB) error = %v", err)
		}
		if len(lines) != 1 {
			t.Fatalf("readStdin(1 MiB) returned %d lines, want 1", len(lines))
		}
		if len(lines[0]) != stdinMaxLine {
			t.Errorf("readStdin(1 MiB) line = %d bytes, want %d", len(lines[0]), stdinMaxLine)
		}
	})

	t.Run("exactly 1 MiB line with CRLF renders", func(t *testing.T) {
		lines, err := readStdin(fileWith(t, []byte(strings.Repeat("a", stdinMaxLine)+"\r\n")))
		if err != nil {
			t.Fatalf("readStdin(1 MiB CRLF) error = %v", err)
		}
		if len(lines) != 1 {
			t.Fatalf("readStdin(1 MiB CRLF) returned %d lines, want 1", len(lines))
		}
		if len(lines[0]) != stdinMaxLine {
			t.Errorf("readStdin(1 MiB CRLF) line = %d bytes, want %d", len(lines[0]), stdinMaxLine)
		}
	})

	t.Run("line over 1 MiB fails readably", func(t *testing.T) {
		_, err := readStdin(fileWith(t, []byte(strings.Repeat("a", stdinMaxLine+1))))
		if err == nil || !strings.Contains(err.Error(), "line exceeds") {
			t.Errorf("readStdin(1 MiB + 1) error = %v, want line exceeds", err)
		}
	})

	t.Run("over-cap CRLF line fails with the same error", func(t *testing.T) {
		_, err := readStdin(fileWith(t, []byte(strings.Repeat("a", stdinMaxLine+1)+"\r\n")))
		if err == nil || !strings.Contains(err.Error(), "line exceeds") {
			t.Errorf("readStdin(1 MiB + 1 CRLF) error = %v, want line exceeds", err)
		}
	})

	t.Run("closed file fails", func(t *testing.T) {
		if _, err := readStdin(closedFile(t)); err == nil {
			t.Error("readStdin(closed file) error = nil, want stat error")
		}
	})

	t.Run("line over the cap fails readably", func(t *testing.T) {
		_, err := readStdin(fileWith(t, []byte(strings.Repeat("a", 2<<20))))
		if err == nil || !strings.Contains(err.Error(), "line exceeds") {
			t.Errorf("readStdin(2 MiB) error = %v, want line exceeds", err)
		}
	})
}

func TestResolveVersion(t *testing.T) {
	stamped := &debug.BuildInfo{Main: debug.Module{Version: "(devel)"}}
	installed := &debug.BuildInfo{Main: debug.Module{Version: "v3.0.0"}}

	cases := []struct {
		name    string
		stamped string
		info    *debug.BuildInfo
		want    string
	}{
		{"ldflags wins", "abc123", installed, "abc123"},
		{"go install falls back to module version", "devel", installed, "v3.0.0"},
		{"go build stays devel", "devel", stamped, "devel"},
		{"no build info stays devel", "devel", nil, "devel"},
		{"empty stamped falls through", "", installed, "v3.0.0"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := resolveVersion(tc.stamped, tc.info); got != tc.want {
				t.Errorf("resolveVersion(%q, %v) = %q, want %q", tc.stamped, tc.info, got, tc.want)
			}
		})
	}
}
