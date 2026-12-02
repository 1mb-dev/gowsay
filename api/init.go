package api

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/1mb-dev/gowsay/v3/cow"
)

const (
	// maxSignatureSkew bounds the replay window Slack recommends.
	maxSignatureSkew = 5 * time.Minute
	// rejectLogInterval caps rejection log lines per reason.
	rejectLogInterval = 5 * time.Second
)

// Slash request rejection reasons, logged as a label so operators can tell a
// missing secret from a clock fault without exposing the request.
const (
	reasonNoSecret         = "no-secret"
	reasonBadSignature     = "bad-signature"
	reasonExpiredTimestamp = "expired-timestamp"
)

// NewModule creates a new API handler module with configuration from environment
func NewModule() *Module {
	columns := 40
	if colStr := os.Getenv("GOWSAY_COLUMNS"); colStr != "" {
		if col, err := strconv.Atoi(colStr); err == nil && col > 0 {
			columns = col
		}
	}

	return &Module{
		signingSecret: os.Getenv(envSigningSecret),
		columns:       columns,
		publicURL:     publicURLFromEnv(),
	}
}

// publicURLFromEnv reads GOWSAY_PUBLIC_URL. Anything but an absolute http(s)
// origin is ignored with a warning: a malformed value would silently produce
// relative or credential-bearing canonical and Open Graph URLs. The origin is
// rebuilt from the parsed scheme and host, so userinfo, a path, a query or a
// fragment can never reach the page. The rejected value is not logged: it may
// carry credentials, which is one reason it is rejected.
func publicURLFromEnv() string {
	raw := strings.TrimSuffix(strings.TrimSpace(os.Getenv(envPublicURL)), "/")
	if raw == "" {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") ||
		u.Host == "" || u.User != nil || u.Path != "" ||
		u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		slog.Warn("ignoring GOWSAY_PUBLIC_URL", "want", "an absolute http(s) origin")
		return ""
	}
	return u.Scheme + "://" + u.Host
}

// SayStatus reports whether /say can authenticate requests, for /health.
func (m *Module) SayStatus() string {
	if m.signingSecret == "" {
		return "disabled"
	}
	return "enabled"
}

// PublicURLSet reports whether GOWSAY_PUBLIC_URL gave the page an origin.
func (m *Module) PublicURLSet() bool {
	return m.publicURL != ""
}

// Gowsay handles Slack /moo command requests
func (m *Module) Gowsay(w http.ResponseWriter, r *http.Request) {
	if r.ContentLength > maxRequestBodyBytes {
		http.Error(w, "request body too large", http.StatusRequestEntityTooLarge)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxRequestBodyBytes)
	body, err := io.ReadAll(r.Body)
	if err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			http.Error(w, "request body too large", http.StatusRequestEntityTooLarge)
			return
		}
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}

	if reason := m.verifySlackRequest(r, body, time.Now()); reason != "" {
		m.reject(w, reason)
		return
	}

	// Every field comes from the same bytes the signature covered.
	r.Body = io.NopCloser(bytes.NewReader(body))
	if err := parseForm(r); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}

	text := normalizeText(r.PostFormValue(fieldText))
	if strings.TrimSpace(text) == "" {
		m.motd(w)
		return
	}

	parts := sanitize(strings.Split(text, " "))
	if len(parts) == 0 {
		m.motd(w)
		return
	}

	if len(parts) == 1 && (parts[0] == commandList || parts[0] == commandHelp) {
		writeJSON(w, SlackResponse{
			ResponseType: responseEphemeral,
			Text:         GetUsageString(),
			Attachments:  []Attachment{{Text: GetHelpString()}},
		}, http.StatusOK)
		return
	}

	if len(parts) > 0 && parts[0] == commandSurprise {
		parts = parts[1:]
		if len(parts) == 0 {
			parts = []string{cow.RandomMessage()}
		}
		output := cow.Render([]string{strings.Join(parts, " ")}, cow.RandomCow(), cow.RandomMood(), cow.ActionSay, m.columns)
		writeJSON(w, SlackResponse{ResponseType: responseInChannel, Text: formatSlackCode(output)}, http.StatusOK)
		return
	}

	action := cow.ActionSay
	cowName := defaultCow
	mood := ""

	if len(parts) > 1 && parts[0] == cow.ActionThink {
		action = cow.ActionThink
		parts = parts[1:]
	}

	if len(parts) > 1 {
		if cow.Exists(parts[0]) {
			cowName = parts[0]
			parts = parts[1:]
		} else if parts[0] == commandRandom {
			cowName = cow.RandomCow()
			parts = parts[1:]
		}

		if len(parts) > 0 && cow.MoodExists(parts[0]) {
			mood = parts[0]
			parts = parts[1:]
		} else if len(parts) > 0 && parts[0] == commandRandom {
			mood = cow.RandomMood()
			parts = parts[1:]
		}
	}

	if len(parts) == 0 {
		parts = append(parts, cow.RandomMessage())
	}

	slog.Info("slack command", "command", "/moo", "action", action, "cow", cowName, "mood", mood, "text_len", len(strings.Join(parts, " ")))
	output := cow.Render([]string{strings.Join(parts, " ")}, cowName, mood, action, m.columns)
	writeJSON(w, SlackResponse{ResponseType: responseInChannel, Text: formatSlackCode(output)}, http.StatusOK)
}

// verifySlackRequest returns a rejection reason, or "" when the signature is valid.
func (m *Module) verifySlackRequest(r *http.Request, body []byte, now time.Time) string {
	if m.signingSecret == "" {
		return reasonNoSecret
	}
	timestamp := r.Header.Get(slackTimestampHeader)
	secs, err := strconv.ParseInt(timestamp, 10, 64)
	if err != nil {
		return reasonBadSignature
	}
	if now.Sub(time.Unix(secs, 0)).Abs() > maxSignatureSkew {
		return reasonExpiredTimestamp
	}

	mac := hmac.New(sha256.New, []byte(m.signingSecret))
	mac.Write([]byte(signatureVersion + ":" + timestamp + ":"))
	mac.Write(body)
	want := signaturePrefix + hex.EncodeToString(mac.Sum(nil))
	if !hmac.Equal([]byte(want), []byte(r.Header.Get(slackSignatureHeader))) {
		return reasonBadSignature
	}
	return ""
}

func (m *Module) reject(w http.ResponseWriter, reason string) {
	if m.rejectLog.allow(reason, time.Now()) {
		slog.Warn("slack request rejected", "reason", reason)
	}
	http.Error(w, "unauthorized", http.StatusUnauthorized)
}

// formatSlackCode renders Slack's fenced code block. Each three-backtick
// sequence becomes three apostrophes, so user text cannot close the fence and
// the balloon keeps its width; &<> are entity-encoded because Slack treats them
// as control characters.
func formatSlackCode(output string) string {
	output = strings.ReplaceAll(output, "```", "'''")
	output = strings.ReplaceAll(output, "&", "&amp;")
	output = strings.ReplaceAll(output, "<", "&lt;")
	output = strings.ReplaceAll(output, ">", "&gt;")
	return "```\n" + output + "\n```"
}

func (m *Module) motd(w http.ResponseWriter) {
	motd := cow.Render([]string{cow.RandomMessage()}, cow.RandomCow(), cow.RandomMood(), cow.ActionSay, m.columns)
	_, err := w.Write([]byte(motd))
	if err != nil {
		slog.Error("failed to write motd response", "error", err)
	}
}

func sanitize(s []string) []string {
	var r []string
	for _, str := range s {
		if strings.TrimSpace(str) != "" {
			r = append(r, str)
		}
	}
	return r
}

// reasonLimiter caps log lines per rejection reason.
type reasonLimiter struct {
	mu   sync.Mutex
	last map[string]time.Time
}

func (l *reasonLimiter) allow(reason string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.last == nil {
		l.last = make(map[string]time.Time)
	}
	if last, ok := l.last[reason]; ok && now.Sub(last) < rejectLogInterval {
		return false
	}
	l.last[reason] = now
	return true
}
