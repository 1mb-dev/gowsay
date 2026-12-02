package cow

import (
	"bytes"
	"strings"
	"testing"
	"unicode/utf8"

	runewidth "github.com/mattn/go-runewidth"
)

func TestRender(t *testing.T) {
	tests := []struct {
		name    string
		text    []string
		cow     string
		mood    string
		action  string
		columns int
	}{
		{
			name:    "simple message",
			text:    []string{"hello world"},
			cow:     "default",
			mood:    "",
			action:  ActionSay,
			columns: 40,
		},
		{
			name:    "think action",
			text:    []string{"thinking"},
			cow:     "default",
			mood:    "dead",
			action:  ActionThink,
			columns: 40,
		},
		{
			name:    "multi-line",
			text:    []string{"line 1", "line 2", "line 3"},
			cow:     "dragon",
			mood:    "wired",
			action:  ActionSay,
			columns: 40,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := Render(tt.text, tt.cow, tt.mood, tt.action, tt.columns)

			// Validate non-empty output
			if result == "" {
				t.Error("Render() returned empty string")
			}

			// Validate multi-line structure (balloon + cow)
			lines := strings.Split(result, "\n")
			if len(lines) < 3 {
				t.Errorf("Expected multi-line output with balloon and cow, got %d lines", len(lines))
			}

			// Validate balloon structure (should have border characters)
			hasBorder := strings.Contains(result, "-") || strings.Contains(result, "_")
			if !hasBorder {
				t.Error("Output should contain speech/thought balloon borders (-/_)")
			}

			// Validate cow ASCII art presence
			hasCowArt := strings.Contains(result, "\\") || strings.Contains(result, "/")
			if !hasCowArt {
				t.Error("Output should contain cow ASCII art (backslashes/slashes)")
			}

			// Validate text content appears in output
			for _, line := range tt.text {
				if !strings.Contains(result, line) {
					t.Errorf("Output should contain input text: %s", line)
				}
			}

			// Validate action-specific rendering
			if tt.action == ActionThink {
				// Think bubbles use 'o' or 'O' characters
				if !strings.Contains(result, "o") && !strings.Contains(result, "O") {
					t.Error("Think action should use thought bubbles (o/O)")
				}
			} else {
				// Say action uses backslashes
				if !strings.Contains(result, "\\") {
					t.Error("Say action should use speech indicators (backslashes)")
				}
			}

			// Validate mood affects eyes (if mood specified)
			if tt.mood != "" {
				// Eyes should be present in the cow
				hasEyes := false
				for _, line := range lines {
					// Most cows have eyes represented by characters like oo, OO, XX, etc.
					if strings.Count(line, "o") >= 2 || strings.Count(line, "O") >= 2 ||
						strings.Count(line, "x") >= 2 || strings.Count(line, "X") >= 2 ||
						strings.Count(line, "@") >= 2 || strings.Count(line, "*") >= 2 {
						hasEyes = true
						break
					}
				}
				if !hasEyes {
					t.Log("Warning: Mood specified but couldn't detect eye changes in cow")
				}
			}
		})
	}
}

func TestRandomCow(t *testing.T) {
	cow := RandomCow()
	if cow == "" {
		t.Error("RandomCow() returned empty string")
	}
	if !Exists(cow) {
		t.Errorf("RandomCow() returned non-existent cow: %s", cow)
	}
}

func TestList(t *testing.T) {
	cows := List()
	if len(cows) == 0 {
		t.Error("List() returned empty list")
	}
	if len(cows) < 40 {
		t.Errorf("List() returned too few cows: got %d, want at least 40", len(cows))
	}
	for _, c := range cows {
		if !Exists(c) {
			t.Errorf("List() includes non-existent cow: %s", c)
		}
	}
}

func TestListMatchesCows(t *testing.T) {
	if len(cowNames) != len(cows) {
		t.Fatalf("cowNames has %d entries, cows map has %d", len(cowNames), len(cows))
	}
	seen := make(map[string]bool, len(cowNames))
	for _, name := range cowNames {
		if seen[name] {
			t.Errorf("duplicate cow name in cowNames: %s", name)
		}
		seen[name] = true
		if _, ok := cows[name]; !ok {
			t.Errorf("cowNames lists %s with no definition", name)
		}
	}
	for name := range cows {
		if !seen[name] {
			t.Errorf("cows defines %s but cowNames does not list it", name)
		}
	}
}

func TestClampColumns(t *testing.T) {
	tests := []struct {
		in, want int
	}{
		{-5, defaultColumns},
		{0, defaultColumns},
		{1, 1},
		{defaultColumns, defaultColumns},
		{maxColumns, maxColumns},
		{maxColumns + 1, maxColumns},
	}
	for _, tt := range tests {
		if got := ClampColumns(tt.in); got != tt.want {
			t.Errorf("ClampColumns(%d) = %d, want %d", tt.in, got, tt.want)
		}
	}
}

func TestRenderClampsColumns(t *testing.T) {
	const text = "the quick brown fox jumps over the lazy dog and keeps running far away"
	for _, columns := range []int{-5, 0} {
		out := Render([]string{text}, "default", "", ActionSay, columns)
		for line := range strings.SplitSeq(out, "\n") {
			if runewidth.StringWidth(line) > defaultColumns+4 {
				t.Errorf("columns=%d: line width %d exceeds %d: %q", columns, runewidth.StringWidth(line), defaultColumns+4, line)
			}
		}
	}
}

func TestExists(t *testing.T) {
	tests := []struct {
		name string
		cow  string
		want bool
	}{
		{"default exists", "default", true},
		{"dragon exists", "dragon", true},
		{"nonexistent", "nonexistent", false},
		{"empty", "", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Exists(tt.cow); got != tt.want {
				t.Errorf("Exists(%s) = %v, want %v", tt.cow, got, tt.want)
			}
		})
	}
}

func TestRandomMood(t *testing.T) {
	mood := RandomMood()
	if mood == "" {
		t.Error("RandomMood() returned empty string")
	}
	if !MoodExists(mood) {
		t.Errorf("RandomMood() returned non-existent mood: %s", mood)
	}
}

func TestListMoods(t *testing.T) {
	moods := ListMoods()
	if len(moods) == 0 {
		t.Error("ListMoods() returned empty list")
	}
	if len(moods) < 5 {
		t.Errorf("ListMoods() returned too few moods: got %d, want at least 5", len(moods))
	}
}

func TestMoodExists(t *testing.T) {
	tests := []struct {
		name string
		mood string
		want bool
	}{
		{"borg exists", "borg", true},
		{"dead exists", "dead", true},
		{"nonexistent", "nonexistent", false},
		{"empty", "", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := MoodExists(tt.mood); got != tt.want {
				t.Errorf("MoodExists(%s) = %v, want %v", tt.mood, got, tt.want)
			}
		})
	}
}

func TestRandomMessage(t *testing.T) {
	msg := RandomMessage()
	if msg == "" {
		t.Error("RandomMessage() returned empty string")
	}
}

func TestMaxWidth(t *testing.T) {
	tests := []struct {
		name string
		msgs []string
		want int
	}{
		{"empty", []string{}, -1},
		{"single", []string{"hello"}, 5},
		{"multiple", []string{"hi", "hello", "hey"}, 5},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := maxWidth(tt.msgs); got != tt.want {
				t.Errorf("maxWidth() = %v, want %v", got, tt.want)
			}
		})
	}
}

// Edge case tests

func TestRender_Unicode(t *testing.T) {
	tests := []struct {
		name string
		text []string
	}{
		{
			name: "chinese_characters",
			text: []string{"你好世界"},
		},
		{
			name: "emoji",
			text: []string{"Hello 🐄🐮 World"},
		},
		{
			name: "mixed_unicode",
			text: []string{"Café", "日本語", "مرحبا"},
		},
		{
			name: "rtl_text",
			text: []string{"שלום עולם"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := Render(tt.text, "default", "", ActionSay, 40)

			if result == "" {
				t.Error("Unicode text should render without crashing")
			}

			// Verify text is present (may be wrapped or modified)
			for _, line := range tt.text {
				// Check that at least some characters from the input are present
				if !strings.Contains(result, string([]rune(line)[0])) {
					t.Logf("Warning: Unicode text may not be preserved: %s", line)
				}
			}
		})
	}
}

func TestRender_LargeInput(t *testing.T) {
	tests := []struct {
		name     string
		textGen  func() []string
		maxLines int
	}{
		{
			name: "very_long_single_line",
			textGen: func() []string {
				return []string{strings.Repeat("word ", 1000)}
			},
			maxLines: 200,
		},
		{
			name: "many_lines",
			textGen: func() []string {
				lines := make([]string, 100)
				for i := range lines {
					lines[i] = "This is line " + string(rune('A'+i%26))
				}
				return lines
			},
			maxLines: 150,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			text := tt.textGen()
			result := Render(text, "default", "", ActionSay, 40)

			if result == "" {
				t.Error("Large input should render without crashing")
			}

			// Verify output is reasonable (not exponentially large)
			lineCount := strings.Count(result, "\n")
			if lineCount > tt.maxLines {
				t.Errorf("Output too large: %d lines (max %d)", lineCount, tt.maxLines)
			}
		})
	}
}

func TestRender_EmptyAndWhitespace(t *testing.T) {
	tests := []struct {
		name string
		text []string
	}{
		{
			name: "empty_string",
			text: []string{""},
		},
		{
			name: "whitespace_only",
			text: []string{"   ", "\t\t", "  "},
		},
		{
			name: "mixed_empty_and_text",
			text: []string{"", "hello", "", "world", ""},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Should not crash
			result := Render(tt.text, "default", "", ActionSay, 40)
			if result == "" {
				t.Error("Should return output even for empty/whitespace input")
			}
		})
	}
}

func TestRender_SpecialCharacters(t *testing.T) {
	tests := []struct {
		name string
		text []string
	}{
		{
			name: "quotes_and_escapes",
			text: []string{`"Hello" 'World' \n \t`},
		},
		{
			name: "symbols",
			text: []string{"!@#$%^&*()_+-=[]{}|;:,.<>?"},
		},
		{
			name: "newlines_in_text",
			text: []string{"line1\nline2\nline3"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := Render(tt.text, "default", "", ActionSay, 40)
			if result == "" {
				t.Error("Special characters should not break rendering")
			}
		})
	}
}

// stripLayout removes the characters wrapping may add or drop.
func stripLayout(s string) string {
	s = strings.ReplaceAll(s, " ", "")
	return strings.ReplaceAll(s, "\n", "")
}

// zwjFamily builds a family emoji with zero-width joiners; the joiners are
// runes here because a literal in source trips staticcheck ST1018.
func zwjFamily() string {
	return string([]rune{0x1F468, 0x200D, 0x1F469, 0x200D, 0x1F467})
}

func TestWrapLines(t *testing.T) {
	const cjk = "你好世界你好世界你好世界" // 12 runes, 24 cells
	tests := []struct {
		name    string
		in      string
		columns int
		want    []string
		soft    bool // a single cluster wider than columns may exceed it
	}{
		{"cjk", cjk, 10, []string{"你好世界你", "好世界你好", "世界"}, false},
		{"long token", strings.Repeat("a", 120), 20, nil, false},
		{"prose", "the quick brown fox jumps over the lazy dog", 20, nil, false},
		{"mixed", "ab 你好世界", 10, []string{"ab 你好世", "界"}, false},
		{"newline", "line1\nline2", 40, []string{"line1", "line2"}, false},
		{"double space", "a  b", 40, []string{"a  b"}, false},
		{"tab", "a\tb", 40, []string{"a        b"}, false},
		{"wide rune at one column", "你好", 1, []string{"你", "好"}, true},
		{"space at one column", "a b", 1, []string{"a", "b"}, false},
		{"spaces only at one column", "   ", 1, []string{""}, false},
		{"ideographic space", "　", 40, []string{"　"}, false},
		{"empty", "", 40, []string{""}, false},
		{"zwj emoji", zwjFamily() + " ok", 40, []string{zwjFamily() + " ok"}, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in := strings.ReplaceAll(tt.in, "\t", "        ")
			got := wrapLines(in, tt.columns)
			if tt.want != nil && (len(got) != len(tt.want) || strings.Join(got, "\n") != strings.Join(tt.want, "\n")) {
				t.Errorf("wrapLines(%q, %d) = %q, want %q", tt.in, tt.columns, got, tt.want)
			}
			for _, line := range got {
				w := runewidth.StringWidth(line)
				if w > tt.columns && (!tt.soft || utf8.RuneCountInString(line) != 1) {
					t.Errorf("line %q is %d cells, over columns=%d", line, w, tt.columns)
				}
			}
			if stripLayout(strings.Join(got, "")) != stripLayout(in) {
				t.Errorf("wrapping lost or reordered text: %q -> %q", in, got)
			}
		})
	}
}

// balloonLines returns everything up to the closing border. Cow art is wider
// than the balloon and must not be measured against the column budget.
func balloonLines(out string) []string {
	lines := strings.Split(out, "\n")
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if len(trimmed) > 1 && strings.Trim(trimmed, "-") == "" {
			return lines[:i+1]
		}
	}
	return lines
}

func assertBalloon(t *testing.T, out string, columns int) {
	t.Helper()
	lines := balloonLines(out)
	if len(lines) < 3 {
		t.Fatalf("no balloon in output: %q", out)
	}
	border := runewidth.StringWidth(lines[0])
	if got := runewidth.StringWidth(lines[len(lines)-1]); got != border {
		t.Errorf("top border is %d cells, bottom border is %d", border, got)
	}
	if border > columns+3 {
		t.Errorf("balloon border is %d cells, over columns+3=%d", border, columns+3)
	}
	for _, line := range lines[1 : len(lines)-1] {
		if got := runewidth.StringWidth(line); got != border+1 {
			t.Errorf("content line %q is %d cells, want %d", line, got, border+1)
		}
	}
}

// TestMeasure checks Measure against a table and against the balloon Render
// draws: the top border is width+3 cells, and the content rows sit between the
// borders.
func TestMeasure(t *testing.T) {
	tests := []struct {
		name      string
		text      string
		columns   int
		wantLines int
		wantWidth int
	}{
		{"blank lines count", "xxxxxxxxxx\n\n\n", 40, 4, 10},
		{"words wrap", "aaaa bbbb cccc", 4, 3, 4},
		{"wide runes", "日本語", 4, 2, 4},
		{"long token", strings.Repeat("x", 12), 5, 3, 5},
		{"tab expands", "a\tb", 40, 1, 10},
		{"columns clamp", strings.Repeat("x", 600), 1000, 2, 500},
		{"empty string", "", 40, 1, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			lines, width := Measure([]string{tt.text}, tt.columns)
			if lines != tt.wantLines || width != tt.wantWidth {
				t.Errorf("Measure = %d, %d; want %d, %d", lines, width, tt.wantLines, tt.wantWidth)
			}
			drawn := balloonLines(Render([]string{tt.text}, "default", "", ActionSay, tt.columns))
			if got := len(drawn) - 2; got != lines {
				t.Errorf("Render drew %d lines, Measure says %d", got, lines)
			}
			if got := runewidth.StringWidth(drawn[0]) - 3; got != width {
				t.Errorf("Render drew width %d, Measure says %d", got, width)
			}
		})
	}

	if lines, width := Measure(nil, 40); lines != 0 || width != 0 {
		t.Errorf("Measure(nil) = %d, %d; want 0, 0", lines, width)
	}
}

func TestRenderBalloonWidths(t *testing.T) {
	tests := []struct {
		name    string
		text    []string
		columns int
	}{
		{"cjk", []string{"你好世界你好世界你好世界"}, 10},
		{"long token", []string{strings.Repeat("a", 120)}, 20},
		{"prose", []string{"the quick brown fox jumps over the lazy dog"}, 20},
		{"mixed", []string{"ab 你好世界"}, 10},
		{"empty string", []string{""}, 40},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assertBalloon(t, Render(tt.text, "default", "", ActionSay, tt.columns), tt.columns)
		})
	}
}

func TestRenderCowKeepsAngleBrackets(t *testing.T) {
	for name, art := range cows {
		out := renderCow(&Face{Eyes: "o", Tongue: " ", Thoughts: "\\", cowfile: name})
		if strings.Contains(out, "&lt;") || strings.Contains(out, "&gt;") || strings.Contains(out, "&amp;") {
			t.Errorf("%s: art was entity-encoded", name)
		}
		if strings.Contains(art, "<") != strings.Contains(out, "<") {
			t.Errorf("%s: a literal < was lost or invented", name)
		}
	}
}

func TestRenderCowLeavesNoPlaceholders(t *testing.T) {
	for name := range cows {
		out := renderCow(&Face{Eyes: "E", Tongue: "T", Thoughts: "X", cowfile: name})
		if strings.Contains(out, "{{") {
			t.Errorf("%s: placeholder left after render", name)
		}
	}
}

func TestRenderCowDoesNotRescanValues(t *testing.T) {
	out := renderCow(&Face{Eyes: "{{.Thoughts}}", Tongue: "T", Thoughts: "X", cowfile: "apt"})
	if !strings.Contains(out, "{{.Thoughts}}") {
		t.Error("a placeholder-shaped value should be emitted literally, not re-substituted")
	}
}

func TestRenderEmptyInput(t *testing.T) {
	out := Render([]string{""}, "default", "", ActionSay, 40)
	lines := strings.Split(out, "\n")
	if len(lines) < 3 || lines[0] != " __" || lines[1] != "<  >" || lines[2] != " --" {
		t.Errorf("empty input should draw a zero-width balloon, got %q", lines[:min(3, len(lines))])
	}
}

func TestRenderNilInput(t *testing.T) {
	assertBalloon(t, Render(nil, "default", "", ActionSay, 40), 40)
}

func TestRenderTotalFunction(t *testing.T) {
	inputs := [][]string{
		nil,
		{},
		{""},
		{"   "},
		{"\t"},
		{"a\tb"},
		{"a\nb"},
		{"\x00a"},
		{"é"},
		{zwjFamily()},
		{strings.Repeat("a", 64<<10)},
	}
	for _, columns := range []int{1, 500} {
		for _, in := range inputs {
			out := Render(in, "default", "", ActionSay, columns)
			if out == "" {
				t.Errorf("columns=%d input=%q: empty output", columns, in)
			}
			if !utf8.ValidString(out) {
				t.Errorf("columns=%d input=%q: output is not valid UTF-8", columns, in)
			}
		}
	}
}

func BenchmarkRenderLargeToken(b *testing.B) {
	text := []string{strings.Repeat("a", 64<<10)}
	b.ReportAllocs()
	for b.Loop() {
		_ = Render(text, "default", "", ActionSay, 40)
	}
}

// BenchmarkCLIRender and BenchmarkCLIRenderLongText are cited by name in
// docs/TECHNICAL_BLOG.md; keep the names stable.
func BenchmarkCLIRender(b *testing.B) {
	text := []string{"Hello", "World"}
	for b.Loop() {
		_ = Render(text, "default", "", ActionSay, 40)
	}
}

func BenchmarkCLIRenderLongText(b *testing.B) {
	var buf bytes.Buffer
	for range 100 {
		buf.WriteString("This is a long line of text that will be wrapped. ")
	}
	text := []string{buf.String()}

	for b.Loop() {
		_ = Render(text, "default", "", ActionSay, 40)
	}
}
