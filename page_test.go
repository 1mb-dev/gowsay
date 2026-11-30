package main

import (
	"html/template"
	"io"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/1mb-dev/gowsay/v2/api"
	"github.com/1mb-dev/gowsay/v2/cow"
)

// escapeArt is what html/template's text-node escaper does to a <pre>'s
// contents: template.HTMLEscapeString, with '+' as &#43;. Measured across all
// 256 single-byte inputs; those are the only two transformations. The test
// compares escaped bytes rather than unescaping the page because
// unescape-then-compare also passes when the art is injected as template.HTML.
func escapeArt(s string) string {
	return strings.ReplaceAll(template.HTMLEscapeString(s), "+", "&#43;")
}

const artOpen = `<pre id="art">`

// artOf returns the bytes inside the art element.
func artOf(t *testing.T, body string) string {
	t.Helper()
	i := strings.Index(body, artOpen)
	if i < 0 {
		t.Fatalf("page has no %s element:\n%s", artOpen, body)
	}
	rest := body[i+len(artOpen):]
	j := strings.Index(rest, "</pre>")
	if j < 0 {
		t.Fatal("art element is not closed")
	}
	return rest[:j]
}

func newPageServer(t *testing.T) *httptest.Server {
	t.Helper()
	t.Setenv("GOWSAY_COLUMNS", "")
	srv := httptest.NewServer(routes(api.NewModule()))
	t.Cleanup(srv.Close)
	return srv
}

func fetchPage(t *testing.T, srv *httptest.Server, url string) string {
	t.Helper()
	resp, err := srv.Client().Get(url)
	if err != nil {
		t.Fatalf("GET %s: %v", url, err)
	}
	defer func() { _ = resp.Body.Close() }()
	var b strings.Builder
	if _, err := io.Copy(&b, resp.Body); err != nil {
		t.Fatalf("read body: %v", err)
	}
	return b.String()
}

// defaultBalloon is the literal default page, captured from the renderer and
// held here so one row of the table does not derive its expectation from the
// code under test.
const defaultBalloon = ` ______
< moo. >
 ------
        \   ^__^
         \  (oo)\_______
            (__)\       )\/\
                ||----w |
                ||     ||
`

func TestPageServerRendersCow(t *testing.T) {
	srv := newPageServer(t)

	tests := []struct {
		name  string
		query string
		want  string
	}{
		{
			name: "default page",
			want: cow.Render([]string{"moo."}, "default", "", cow.ActionSay, 40),
		},
		{
			name:  "text",
			query: "?t=hello",
			want:  cow.Render([]string{"hello"}, "default", "", cow.ActionSay, 40),
		},
		{
			name:  "script text is escaped",
			query: "?t=%3Cscript%3Ealert(1)%3C%2Fscript%3E",
			want:  cow.Render([]string{"<script>alert(1)</script>"}, "default", "", cow.ActionSay, 40),
		},
		{
			name:  "plus survives the round trip",
			query: "?t=5%2B6",
			want:  cow.Render([]string{"5+6"}, "default", "", cow.ActionSay, 40),
		},
		{
			name:  "cow",
			query: "?c=dragon",
			want:  cow.Render([]string{"moo."}, "dragon", "", cow.ActionSay, 40),
		},
		{
			name:  "unknown cow falls back to default",
			query: "?c=nope",
			want:  cow.Render([]string{"moo."}, "default", "", cow.ActionSay, 40),
		},
		{
			name:  "mood",
			query: "?m=borg",
			want:  cow.Render([]string{"moo."}, "default", "borg", cow.ActionSay, 40),
		},
		{
			name:  "unknown mood falls back to none",
			query: "?m=nope",
			want:  cow.Render([]string{"moo."}, "default", "", cow.ActionSay, 40),
		},
		{
			name:  "action",
			query: "?a=think",
			want:  cow.Render([]string{"moo."}, "default", "", cow.ActionThink, 40),
		},
		{
			name:  "unknown action falls back to say",
			query: "?a=wobble",
			want:  cow.Render([]string{"moo."}, "default", "", cow.ActionSay, 40),
		},
		{
			name: "literal balloon",
			want: defaultBalloon,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			body := fetchPage(t, srv, srv.URL+"/"+tt.query)
			got := artOf(t, body)
			want := escapeArt(tt.want)
			if got != want {
				t.Errorf("art bytes = %q, want %q", got, want)
			}
		})
	}
}

func TestPageArtCarriesNoLiveMarkup(t *testing.T) {
	srv := newPageServer(t)
	body := fetchPage(t, srv, srv.URL+"/?t=%3Cscript%3Ealert(1)%3C%2Fscript%3E")

	if strings.Contains(body, "<script>") {
		t.Error("page contains a live <script> element")
	}
	if !strings.Contains(body, "&lt;script&gt;") {
		t.Error("page does not contain the escaped script text")
	}
}
