package cow

import (
	"fmt"
	"strings"

	runewidth "github.com/mattn/go-runewidth"
	"github.com/mitchellh/go-wordwrap"
)

// Action types for cowsay
const (
	ActionSay   = "say"
	ActionThink = "think"
)

// Face represents the cow's facial expression
type Face struct {
	Eyes     string
	Tongue   string
	Thoughts string
	cowfile  string
}

// Column bounds for text wrapping.
const (
	defaultColumns = 40
	maxColumns     = 500
)

// ClampColumns bounds a requested width to a renderable range.
func ClampColumns(n int) int {
	if n < 1 {
		return defaultColumns
	}
	if n > maxColumns {
		return maxColumns
	}
	return n
}

// Render generates cowsay output with the specified parameters
func Render(text []string, cowName, mood, action string, columns int) string {
	columns = ClampColumns(columns)
	inputs := wrapText(text, columns)
	if len(inputs) == 0 {
		inputs = wrapText([]string{RandomMessage()}, columns)
	}
	width := maxWidth(inputs)
	msgs := padLines(inputs, width)

	face := newFace(cowName, mood)
	balloon := buildBalloon(face, action, msgs, width)
	cow := renderCow(face)

	return fmt.Sprintf("%s%s", balloon, cow)
}

// Measure reports the balloon Render would draw for text at columns: its line
// count and the width of its widest line, in cells. A nil or empty slice
// measures 0, 0, where Render substitutes a random message; an empty string
// is one empty line.
func Measure(text []string, columns int) (lines, width int) {
	inputs := wrapText(text, ClampColumns(columns))
	if len(inputs) == 0 {
		return 0, 0
	}
	return len(inputs), maxWidth(inputs)
}

// newFace creates a face with the specified cow and mood
func newFace(cowName, moodName string) *Face {
	face := &Face{
		Eyes:    "oo",
		Tongue:  "  ",
		cowfile: cowName,
	}

	if moodName != "" {
		if mood, ok := GetMood(moodName); ok {
			face.Eyes = mood.Eyes
			face.Tongue = mood.Tongue
		}
	}

	return face
}

// renderCow substitutes the face into the cow template. The replacer makes one
// pass, so a value that looks like a placeholder is emitted literally.
func renderCow(f *Face) string {
	return strings.NewReplacer(
		"{{.Eyes}}", f.Eyes,
		"{{.Tongue}}", f.Tongue,
		"{{.Thoughts}}", f.Thoughts,
	).Replace(cows[f.cowfile])
}

// wrapText splits each argument into balloon lines no wider than columns.
func wrapText(args []string, columns int) []string {
	var msgs []string
	for _, arg := range args {
		expanded := strings.ReplaceAll(arg, "\t", "        ")
		msgs = append(msgs, wrapLines(expanded, columns)...)
	}
	return msgs
}

// wrapLines wraps one text block. wordwrap keeps the author's space
// boundaries; runewidth.Wrap then enforces the cell budget, which wordwrap
// cannot do because it counts runes and never breaks a long token. A single
// cluster wider than columns is emitted alone: columns is a soft lower bound.
func wrapLines(s string, columns int) []string {
	var out []string
	for line := range strings.SplitSeq(s, "\n") {
		wrapped := wordwrap.WrapString(line, uint(columns))
		parts := strings.Split(runewidth.Wrap(wrapped, columns), "\n")
		// runewidth.Wrap breaks before the first cluster when that cluster is
		// wider than columns, leaving a leading empty line.
		if len(parts) > 1 && parts[0] == "" && line != "" {
			parts = parts[1:]
		}
		// A hard break through a space leaves a part of only spaces, which would
		// draw an empty balloon line. A line of spaces keeps one empty part.
		kept := parts[:0]
		for _, p := range parts {
			if strings.Trim(p, " ") != "" {
				kept = append(kept, p)
			}
		}
		if len(kept) == 0 {
			kept = []string{""}
		}
		out = append(out, kept...)
	}
	return out
}

// padLines pads each line to the specified width
func padLines(msgs []string, width int) []string {
	var ret []string
	for _, m := range msgs {
		s := m + strings.Repeat(" ", width-runewidth.StringWidth(m))
		ret = append(ret, s)
	}
	return ret
}

// buildBalloon constructs the speech/thought balloon
func buildBalloon(f *Face, action string, msgs []string, width int) string {
	lineCount := len(msgs)
	var lines []string

	// Set thoughts connector and determine borders
	var top, bottom, left, right, middle string
	if action == ActionThink {
		f.Thoughts = "o"
		top, bottom, left, right, middle = "(", ")", "(", ")", "("
	} else {
		f.Thoughts = "\\"
		if lineCount == 1 {
			top, bottom = "<", ">"
		} else {
			top, bottom, left, right, middle = "/", "\\", "\\", "/", "|"
		}
	}

	// Build balloon
	lines = append(lines, " "+strings.Repeat("_", width+2))

	if lineCount == 1 {
		lines = append(lines, fmt.Sprintf("%s %s %s", top, msgs[0], bottom))
	} else {
		lines = append(lines, fmt.Sprintf("%s %s %s", top, msgs[0], bottom))
		for i := 1; i < lineCount-1; i++ {
			lines = append(lines, fmt.Sprintf("%s %s %s", middle, msgs[i], middle))
		}
		lines = append(lines, fmt.Sprintf("%s %s %s", left, msgs[lineCount-1], right))
	}

	lines = append(lines, " "+strings.Repeat("-", width+2)+"\n")
	return strings.Join(lines, "\n")
}

// maxWidth returns the maximum display width of all messages
func maxWidth(msgs []string) int {
	max := -1
	for _, m := range msgs {
		w := runewidth.StringWidth(m)
		if w > max {
			max = w
		}
	}
	return max
}
