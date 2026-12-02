package api

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/1mb-dev/gowsay/v3/cow"
)

func postMoo(t *testing.T, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/api/moo", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	(&Module{columns: 40}).APIMoo(w, req)
	return w
}

func decodeMoo(t *testing.T, w *httptest.ResponseRecorder) MooResponse {
	t.Helper()
	var resp MooResponse
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	return resp
}

// TestAPIMooFenceContract pins the exact body: the page strips the fence by
// position (4 / -4), so the fence must be exactly those 8 bytes and nothing
// more may be added at either end.
func TestAPIMooFenceContract(t *testing.T) {
	tests := []struct{ name, text string }{
		{"plain", "hello"},
		{"interior fence", "a ``` b"},
		{"fence at the start", "```js"},
		{"fence at the end", "js```"},
		{"multiline", "one\ntwo"},
		{"empty line", " \n\n "},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			body, err := json.Marshal(MooRequest{Text: tt.text, Columns: 40})
			if err != nil {
				t.Fatal(err)
			}
			w := postMoo(t, string(body))
			if w.Code != http.StatusOK {
				t.Fatalf("status = %d, want 200", w.Code)
			}

			out := decodeMoo(t, w).Output
			rendered := cow.Render([]string{tt.text}, "default", "", cow.ActionSay, 40)
			want := "```\n" + rendered + "\n```"
			if out != want {
				t.Errorf("output = %q, want %q", out, want)
			}
			// The 8-byte property the positional strip depends on.
			if len(out) != len(rendered)+8 {
				t.Errorf("output is %d bytes, want the render's %d plus exactly 8", len(out), len(rendered))
			}
		})
	}
}

// TestAPIMooNormalizesText: the browser normalises CRLF and CR before the
// renderer sees them, so the API must too, or the same bytes render two ways.
func TestAPIMooNormalizesText(t *testing.T) {
	tests := []struct{ name, text, want string }{
		{"crlf", "a\r\nb", "a\nb"},
		{"lone cr", "a\rb", "a\nb"},
		{"mixed", "a\r\nb\rc", "a\nb\nc"},
		{"already lf", "a\nb", "a\nb"},
		{"invalid utf8", "a\xffb", "a�b"},
		{"esc dropped", "a\x1bb", "ab"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			body, err := json.Marshal(MooRequest{Text: tt.text, Columns: 40})
			if err != nil {
				t.Fatal(err)
			}
			w := postMoo(t, string(body))
			if w.Code != http.StatusOK {
				t.Fatalf("status = %d, want 200: %s", w.Code, w.Body)
			}
			got := decodeMoo(t, w).Output
			want := "```\n" + cow.Render([]string{tt.want}, "default", "", cow.ActionSay, 40) + "\n```"
			if got != want {
				t.Errorf("output = %q, want %q", got, want)
			}
		})
	}
}

// TestAPIMooLargeBodyColumnFloor: over the input cap the width floor is an
// explicit 400, not a silent rewrap of a documented 1–500 contract.
func TestAPIMooLargeBodyColumnFloor(t *testing.T) {
	large := strings.Repeat("a", maxInputBytes+1)

	body, err := json.Marshal(MooRequest{Text: large, Columns: 1})
	if err != nil {
		t.Fatal(err)
	}
	w := postMoo(t, string(body))
	if w.Code != http.StatusBadRequest {
		t.Fatalf("large text at columns=1: status = %d, want 400", w.Code)
	}
	var e ErrorResponse
	if err := json.NewDecoder(w.Body).Decode(&e); err != nil {
		t.Fatalf("decode error: %v", err)
	}
	if !strings.Contains(e.Error, "columns must be at least 4") {
		t.Errorf("error = %q, want it to name the floor", e.Error)
	}

	body, err = json.Marshal(MooRequest{Text: large, Columns: minColumnsForLargeBody})
	if err != nil {
		t.Fatal(err)
	}
	if w := postMoo(t, string(body)); w.Code != http.StatusOK {
		t.Errorf("large text at columns=%d: status = %d, want 200", minColumnsForLargeBody, w.Code)
	}

	// The floor is keyed on the text, not on the request: a small message at
	// one column still renders as asked.
	body, err = json.Marshal(MooRequest{Text: "hi", Columns: 1})
	if err != nil {
		t.Fatal(err)
	}
	if w := postMoo(t, string(body)); w.Code != http.StatusOK {
		t.Errorf("small text at columns=1: status = %d, want 200", w.Code)
	}
}

// postMooError posts text at columns and returns the status, the decoded
// error and the body length.
func postMooError(t *testing.T, text string, columns int) (int, string, int) {
	t.Helper()
	body, err := json.Marshal(MooRequest{Text: text, Columns: columns})
	if err != nil {
		t.Fatal(err)
	}
	w := postMoo(t, string(body))
	n := w.Body.Len()
	if w.Code == http.StatusOK {
		return w.Code, "", n
	}
	var e ErrorResponse
	if err := json.NewDecoder(w.Body).Decode(&e); err != nil {
		t.Fatalf("decode error: %v", err)
	}
	return w.Code, e.Error, n
}

// TestAPIMooBalloonCellBudget: every balloon line is padded to the widest, so
// one wide line over many blank ones renders lines x width cells. The pair
// sits either side of 262,144: 521 x 504 over it, 520 x 504 under.
func TestAPIMooBalloonCellBudget(t *testing.T) {
	wide := strings.Repeat("x", 500)

	code, msg, n := postMooError(t, wide+strings.Repeat("\n", 520), 500)
	if code != http.StatusBadRequest {
		t.Fatalf("521 lines of 504 cells: status = %d, want 400", code)
	}
	if !strings.Contains(msg, "the limit is 262144 cells") {
		t.Errorf("error = %q, want it to name the cell limit", msg)
	}
	if n >= 1024 {
		t.Errorf("rejection body is %d bytes, want under 1024", n)
	}

	if code, msg, _ := postMooError(t, wide+strings.Repeat("\n", 519), 500); code != http.StatusOK {
		t.Errorf("520 lines of 504 cells: status = %d, want 200: %s", code, msg)
	}
}

// TestAPIMooBalloonLineBudget: each balloon line costs allocation whatever its
// width, so lines are capped on their own; wrapping counts as well as newlines.
func TestAPIMooBalloonLineBudget(t *testing.T) {
	code, msg, _ := postMooError(t, "a"+strings.Repeat("\n", 8192), 40)
	if code != http.StatusBadRequest {
		t.Fatalf("8193 lines: status = %d, want 400", code)
	}
	if !strings.Contains(msg, "the limit is 8192") {
		t.Errorf("error = %q, want it to name the line limit", msg)
	}

	if code, msg, _ := postMooError(t, "a"+strings.Repeat("\n", 8191), 40); code != http.StatusOK {
		t.Errorf("8192 lines: status = %d, want 200: %s", code, msg)
	}

	code, msg, _ = postMooError(t, strings.Repeat("aaa ", 9000), 4)
	if code != http.StatusBadRequest {
		t.Fatalf("9000 wrapped lines: status = %d, want 400", code)
	}
	if !strings.Contains(msg, "wraps to 9000 lines at 4 columns") {
		t.Errorf("error = %q, want it to name the wrapped count and width", msg)
	}
}

// TestAPIMooAmplificationRejected: 64 KiB of one 500-cell line and blank lines
// rendered 32 MB before the budget.
func TestAPIMooAmplificationRejected(t *testing.T) {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	_ = mw.WriteField("text", strings.Repeat("x", 500)+strings.Repeat("\n", 64000))
	_ = mw.WriteField("columns", "500")
	_ = mw.Close()

	req := httptest.NewRequest(http.MethodPost, "/api/moo", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	w := httptest.NewRecorder()
	(&Module{columns: 40}).APIMoo(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400", w.Code)
	}
	if n := w.Body.Len(); n >= 1024 {
		t.Errorf("response is %d bytes, want under 1024", n)
	}
}

func TestClampBytes(t *testing.T) {
	tests := []struct {
		name string
		in   string
		max  int
		want string
	}{
		{"under", "abc", 8, "abc"},
		{"exact", "abcdefgh", 8, "abcdefgh"},
		{"ascii cut", "abcdefghi", 8, "abcdefgh"},
		// "😀" is 4 bytes; a cut at 2 must fall back to the rune boundary.
		{"straddling rune", "ab😀", 5, "ab"},
		{"boundary is clean", "ab😀", 6, "ab😀"},
		{"cut to nothing", "😀", 1, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := clampBytes(tt.in, tt.max); got != tt.want {
				t.Errorf("clampBytes(%q, %d) = %q, want %q", tt.in, tt.max, got, tt.want)
			}
		})
	}
}

// BenchmarkAPIMooLargeBody records the cost of the largest bodies the floor
// admits, so the number stays reproducible rather than a claim in a doc. The
// text stops short of 64 KiB because the JSON envelope shares the body cap: a
// 64 KiB text is rejected before the renderer sees it.
//
// A single unbreakable token and a stream of words wrap very differently; only
// the words case exercises the balloon's line packing.
func BenchmarkAPIMooLargeBody(b *testing.B) {
	const textBytes = 60 << 10
	cases := map[string]string{
		"token": strings.Repeat("a", textBytes),
		"words": strings.Repeat("ab ", textBytes/3),
	}
	for name, text := range cases {
		body, err := json.Marshal(MooRequest{Text: text, Columns: minColumnsForLargeBody})
		if err != nil {
			b.Fatal(err)
		}
		m := &Module{columns: 40}
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				req := httptest.NewRequest(http.MethodPost, "/api/moo", strings.NewReader(string(body)))
				req.Header.Set("Content-Type", "application/json")
				w := httptest.NewRecorder()
				m.APIMoo(w, req)
				if w.Code != http.StatusOK {
					b.Fatalf("status = %d, want 200: %s", w.Code, w.Body)
				}
			}
		})
	}
}

// TestNormalizeTextDropsControls: control characters in copied art act as
// keystrokes; tab and newline are text, and format characters (ZWJ, ZWSP) are
// not controls.
func TestNormalizeTextDropsControls(t *testing.T) {
	tests := []struct{ name, in, want string }{
		{"esc", "a\x1b[31mb", "a[31mb"},
		{"bel bs nul", "a\x07\x08\x00b", "ab"},
		{"del", "a\x7fb", "ab"},
		{"c1", "a\u0085\u009bb", "ab"},
		{"tab and newline kept", "a\tb\nc", "a\tb\nc"},
		{"crlf and cr folded", "a\r\nb\rc", "a\nb\nc"},
		{"zwj emoji kept", "👩\u200d💻", "👩\u200d💻"},
		{"zwsp kept", "a\u200bb", "a\u200bb"},
		{"invalid utf8", "a\xffb", "a\uFFFDb"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := normalizeText(tt.in); got != tt.want {
				t.Errorf("normalizeText(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}
