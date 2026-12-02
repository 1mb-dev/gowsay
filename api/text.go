package api

import (
	"strings"
	"unicode"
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
// surviving to the renderer's width arithmetic. Control characters other than
// tab and newline are dropped: pasted into a terminal, they are acted on, not
// shown.
func normalizeText(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	if !utf8.ValidString(s) {
		s = strings.ToValidUTF8(s, "�")
	}
	return strings.Map(dropControl, s)
}

// dropControl removes control characters (C0, DEL, C1) except tab and newline.
func dropControl(r rune) rune {
	if r != '\t' && r != '\n' && unicode.IsControl(r) {
		return -1
	}
	return r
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
