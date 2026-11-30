package api

import (
	"strings"
	"unicode/utf8"
)

const (
	// maxInputBytes is the page's message cap. The request body cap is larger;
	// this one bounds what the page will send and what a shared link carries.
	maxInputBytes = 8192

	// minColumnsForLargeBody is the width floor for a message over
	// maxInputBytes. Rendering 64 KiB at one column costs ~30 ms and ~18 MB
	// per request; below the floor the request is rejected rather than
	// silently rewrapped, because a silent floor is a hidden default.
	minColumnsForLargeBody = 4
)

// normalizeText makes a message render the same in a browser and in a Slack
// message. Browsers normalise CRLF and lone CR to LF before the DOM sees them,
// and Go's renderer would keep a CR as balloon content, so the two would
// disagree on the same bytes. Invalid UTF-8 becomes U+FFFD rather than
// surviving to the renderer's width arithmetic.
func normalizeText(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	if utf8.ValidString(s) {
		return s
	}
	return strings.ToValidUTF8(s, "�")
}

// clampBytes truncates s to at most max bytes without splitting a rune.
func clampBytes(s string, max int) string {
	if len(s) <= max {
		return s
	}
	cut := max
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut]
}
