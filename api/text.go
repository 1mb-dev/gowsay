package api

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/1mb-dev/gowsay/v3/cow"
)

const (
	// maxInputBytes is the page's message cap. The request body cap is larger;
	// this one bounds what the page will send and what a shared link carries.
	maxInputBytes = 8192

	// minColumnsForLargeBody is the width floor for a message over
	// maxInputBytes. Below the floor the request is rejected rather than
	// silently rewrapped: a silent floor is a hidden default.
	minColumnsForLargeBody = 4

	// maxBalloonLines and maxBalloonCells bound one render on an
	// unauthenticated path. Cells are lines x (widest line + 4): every line is
	// padded to the widest. Lines are capped on their own: each costs
	// allocation whatever its width, so a cell budget alone admits tens of
	// thousands of short lines.
	maxBalloonLines = 8192
	maxBalloonCells = 262144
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

// balloonError returns why text at columns renders past the balloon limits,
// or "" when it fits. Every source line renders at least one balloon line, so
// the newline count is a lower bound that rejects without wrapping.
func balloonError(text string, columns int) string {
	if n := strings.Count(text, "\n") + 1; n > maxBalloonLines {
		return fmt.Sprintf("text has %d lines; the limit is %d: shorten the text", n, maxBalloonLines)
	}
	lines, width := cow.Measure([]string{text}, columns)
	if lines > maxBalloonLines {
		return fmt.Sprintf("text wraps to %d lines at %d columns; the limit is %d: shorten the text or raise columns",
			lines, cow.ClampColumns(columns), maxBalloonLines)
	}
	if lines*(width+4) > maxBalloonCells {
		return fmt.Sprintf("text renders %d lines of %d cells; the limit is %d cells in all: shorten the text, drop blank lines or lower columns",
			lines, width+4, maxBalloonCells)
	}
	return ""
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
