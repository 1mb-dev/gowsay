package main

import (
	"bytes"
	"html/template"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/1mb-dev/gowsay/v3/api"
	"github.com/1mb-dev/gowsay/v3/cow"
	"github.com/1mb-dev/gowsay/v3/web"
)

// escapeArt is what html/template's text-node escaper does to a <pre>'s
// contents: template.HTMLEscapeString, with '+' as &#43;. Measured across all
// 256 single-byte inputs; those are the only two transformations. The test
// compares escaped bytes rather than unescaping the page because
// unescape-then-compare also passes when the art is injected as template.HTML.
func escapeArt(s string) string {
	return strings.ReplaceAll(template.HTMLEscapeString(s), "+", "&#43;")
}

// artOf returns the bytes inside the art element.
func artOf(t *testing.T, body string) string {
	t.Helper()
	i := strings.Index(body, `id="art"`)
	if i < 0 {
		t.Fatalf("page has no art element:\n%s", body)
	}
	_, afterOpen, ok := strings.Cut(body[i:], ">")
	if !ok {
		t.Fatal("art element is not closed")
	}
	inner, _, ok := strings.Cut(afterOpen, "</pre>")
	if !ok {
		t.Fatal("art element is not closed")
	}
	return inner
}

func newPageServer(t *testing.T) *httptest.Server {
	t.Helper()
	t.Setenv("GOWSAY_COLUMNS", "")
	t.Setenv("GOWSAY_PUBLIC_URL", "")
	srv := httptest.NewServer(routes(api.NewModule()))
	t.Cleanup(srv.Close)
	return srv
}

// TestPageClampsConfiguredColumns: the renderer clamps GOWSAY_COLUMNS, so the
// page must size the art against the width it renders at, not the raw setting.
// An unclamped 600 would emit --cols 604 for art drawn at 500.
func TestPageClampsConfiguredColumns(t *testing.T) {
	t.Setenv("GOWSAY_COLUMNS", "600")
	srv := httptest.NewServer(routes(api.NewModule()))
	t.Cleanup(srv.Close)

	body := fetchPage(t, srv, srv.URL+"/")
	if !strings.Contains(body, `data-columns="500"`) {
		t.Error("page sizes the art against a column count the renderer clamps away")
	}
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
			name:  "crlf is normalised before rendering",
			query: "?t=a%0D%0Ab",
			want:  cow.Render([]string{"a\nb"}, "default", "", cow.ActionSay, 40),
		},
		{
			name:  "invalid utf-8 becomes a replacement character",
			query: "?t=a%FFb",
			want:  cow.Render([]string{"a�b"}, "default", "", cow.ActionSay, 40),
		},
		{
			name:  "whitespace-only falls back to the empty state",
			query: "?t=%20%20",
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

// TestPageDropsControlCharacters: a shared link's control bytes would reach
// the art the copy button puts on the clipboard.
func TestPageDropsControlCharacters(t *testing.T) {
	srv := newPageServer(t)
	body := fetchPage(t, srv, srv.URL+"/?t=a%1Bb%07")
	if strings.ContainsAny(body, "\x1b\x07") {
		t.Error("page carries a control character from the link")
	}
	want := escapeArt(cow.Render([]string{"ab"}, "default", "", cow.ActionSay, 40))
	if got := artOf(t, body); got != want {
		t.Errorf("art is not the render of the text without its controls")
	}
}

// TestPageClampsText: the URL is attacker-shaped and the renderer is not free,
// so the page truncates on a rune boundary before rendering. The field shows
// exactly what was rendered.
func TestPageClampsText(t *testing.T) {
	srv := newPageServer(t)
	tests := []struct {
		name string
		text string
		want string
	}{
		{"under the cap", strings.Repeat("a", 8191), strings.Repeat("a", 8191)},
		{"at the cap", strings.Repeat("a", 8192), strings.Repeat("a", 8192)},
		{"over the cap", strings.Repeat("a", 8193), strings.Repeat("a", 8192)},
		// A 4-byte rune straddling the boundary is dropped whole.
		{"straddling rune", strings.Repeat("a", 8190) + "😀", strings.Repeat("a", 8190)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			body := fetchPage(t, srv, srv.URL+"/?t="+url.QueryEscape(tt.text))
			want := escapeArt(cow.Render([]string{tt.want}, "default", "", cow.ActionSay, 40))
			if got := artOf(t, body); got != want {
				t.Errorf("art is not the render of the truncated text")
			}
			if !strings.Contains(body, ">\n"+tt.want+"</textarea>") {
				t.Error("the field does not carry the truncated text")
			}
		})
	}
}

// TestPageFallsBackPastBalloonBudget: a shared link that asks for a balloon
// past the limits (6,001 lines of 44 cells) renders "moo.", not the text or
// an error page.
func TestPageFallsBackPastBalloonBudget(t *testing.T) {
	srv := newPageServer(t)
	text := strings.Repeat("x", 40) + strings.Repeat("\n", 6000)

	resp, err := srv.Client().Get(srv.URL + "/?t=" + url.QueryEscape(text))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	if len(body) >= 64<<10 {
		t.Errorf("page is %d bytes, want under 64 KiB", len(body))
	}
	want := escapeArt(cow.Render([]string{"moo."}, "default", "", cow.ActionSay, 40))
	if got := artOf(t, string(body)); got != want {
		t.Errorf("art is not the cow saying moo.")
	}
}

func TestPageRejectsUnknownPaths(t *testing.T) {
	srv := newPageServer(t)
	for _, path := range []string{"/nope", "/static/app.js", "/index.html", "/api/nope"} {
		resp, err := srv.Client().Get(srv.URL + path)
		if err != nil {
			t.Fatalf("GET %s: %v", path, err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != 404 {
			t.Errorf("GET %s = %d, want 404", path, resp.StatusCode)
		}
	}
}

// TestPageNoRenderBlockingAssets: one response carries the document, the
// stylesheet and the client, so the first paint waits on nothing. Icons and the
// manifest are browser-fetched after parse, not render-blocking.
func TestPageNoRenderBlockingAssets(t *testing.T) {
	srv := newPageServer(t)
	body := fetchPage(t, srv, srv.URL+"/")
	for _, want := range []string{`<link rel="stylesheet"`, `<script src=`, `<img src=`, "url("} {
		if strings.Contains(body, want) {
			t.Errorf("page references a render-blocking sub-resource: %q", want)
		}
	}
}

// servedTypes is the literal content type of every published asset. It is
// restated here rather than read from web, so a route wired to the wrong file
// or a changed MIME mapping cannot pass by agreeing with itself.
var servedTypes = map[string]string{
	"favicon.svg":           "image/svg+xml",
	"favicon.ico":           "image/vnd.microsoft.icon",
	"apple-touch-icon.png":  "image/png",
	"icon-192.png":          "image/png",
	"icon-512.png":          "image/png",
	"icon-maskable-512.png": "image/png",
	"site.webmanifest":      "application/manifest+json",
	"og.png":                "image/png",
}

// TestPageAssets: every published asset answers on its own exact route with its
// bytes and content type, and a name outside the set 404s.
func TestPageAssets(t *testing.T) {
	srv := newPageServer(t)
	for _, name := range web.AssetNames() {
		wantType, ok := servedTypes[name]
		if !ok {
			t.Errorf("asset %q has no literal contract in this test", name)
			continue
		}
		resp, err := srv.Client().Get(srv.URL + "/" + name)
		if err != nil {
			t.Fatalf("GET /%s: %v", name, err)
		}
		body, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		wantBody, _, _ := web.Asset(name)
		if resp.StatusCode != 200 {
			t.Errorf("GET /%s = %d, want 200", name, resp.StatusCode)
		}
		if got := resp.Header.Get("Content-Type"); got != wantType {
			t.Errorf("GET /%s Content-Type = %q, want %q", name, got, wantType)
		}
		if !bytes.Equal(body, wantBody) {
			t.Errorf("GET /%s served the wrong file's bytes", name)
		}
		if resp.Header.Get("Cache-Control") == "" {
			t.Errorf("GET /%s has no Cache-Control", name)
		}
		if resp.Header.Get("X-Content-Type-Options") != "nosniff" {
			t.Errorf("GET /%s has no nosniff", name)
		}
	}
	for name := range servedTypes {
		if _, _, ok := web.Asset(name); !ok {
			t.Errorf("%q is in the test contract but not in the published set", name)
		}
	}

	resp, err := srv.Client().Get(srv.URL + "/icon-999.png")
	if err != nil {
		t.Fatalf("GET /icon-999.png: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != 404 {
		t.Errorf("GET /icon-999.png = %d, want 404", resp.StatusCode)
	}
}

// TestPageLinksAssets: the document names the icon set, the manifest, both
// theme colours and the share card.
func TestPageLinksAssets(t *testing.T) {
	srv := newPageServer(t)
	body := fetchPage(t, srv, srv.URL+"/")
	for _, want := range []string{
		`<link rel="icon" href="/favicon.ico" sizes="16x16 32x32">`,
		`<link rel="icon" href="/favicon.svg" type="image/svg+xml">`,
		`<link rel="apple-touch-icon" href="/apple-touch-icon.png">`,
		`<link rel="manifest" href="/site.webmanifest">`,
		`<main data-columns="40" data-cap="8192" data-default="moo.">`,
		`8,192-byte cap reached. the rest of your message is not sent.`,
		`<meta name="theme-color" content="#0a0a0a" media="(prefers-color-scheme: dark)">`,
		`<meta name="theme-color" content="#fafafa" media="(prefers-color-scheme: light)">`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("page is missing %q", want)
		}
	}
	assertNoOriginTags(t, body)
}

func assertNoOriginTags(t *testing.T, body string) {
	t.Helper()
	for _, tag := range []string{`rel="canonical"`, `og:url`, `og:image`, `twitter:card`, `twitter:image:alt`} {
		if strings.Contains(body, tag) {
			t.Errorf("page has %s without GOWSAY_PUBLIC_URL", tag)
		}
	}
}

// TestPublicURLOverridesOrigin: an operator behind a proxy sets the origin once
// instead of making the proxy rewrite every response.
func TestPublicURLOverridesOrigin(t *testing.T) {
	t.Setenv("GOWSAY_COLUMNS", "")
	t.Setenv("GOWSAY_PUBLIC_URL", "https://say.example.com/")
	srv := httptest.NewServer(routes(api.NewModule()))
	t.Cleanup(srv.Close)

	body := fetchPage(t, srv, srv.URL+"/")
	for _, want := range []string{
		`<link rel="canonical" href="https://say.example.com/">`,
		`<meta property="og:url" content="https://say.example.com/">`,
		`<meta property="og:image" content="https://say.example.com/og.png">`,
		`<meta property="og:image:alt" content="The gowsay wordmark above an ASCII cow saying moo, with the line 'an ASCII cow says what you type'.">`,
		`<meta name="twitter:card" content="summary_large_image">`,
		`<meta name="twitter:image:alt" content="The gowsay wordmark above an ASCII cow saying moo, with the line 'an ASCII cow says what you type'.">`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("page is missing %q", want)
		}
	}
}

// TestInvalidPublicURLIsIgnored: a value that is not a bare absolute origin is
// dropped, so the page omits the origin tags rather than emitting a relative or
// credential-bearing canonical.
func TestInvalidPublicURLIsIgnored(t *testing.T) {
	for _, value := range []string{
		"gowsay.example.com",
		"https://svc:hunter2@say.example.com",
		"https://say.example.com/base",
		"https://say.example.com?",
		"ftp://say.example.com",
	} {
		t.Run(value, func(t *testing.T) {
			t.Setenv("GOWSAY_COLUMNS", "")
			t.Setenv("GOWSAY_PUBLIC_URL", value)
			srv := httptest.NewServer(routes(api.NewModule()))
			t.Cleanup(srv.Close)

			body := fetchPage(t, srv, srv.URL+"/")
			assertNoOriginTags(t, body)
			if strings.Contains(body, "hunter2") {
				t.Error("credentials from GOWSAY_PUBLIC_URL reached the page")
			}
		})
	}
}

// TestPageCacheAndNosniff: the document echoes the request's text, so no shared
// cache may carry it; the content type is pinned.
func TestPageCacheAndNosniff(t *testing.T) {
	srv := newPageServer(t)
	resp, err := srv.Client().Get(srv.URL + "/")
	if err != nil {
		t.Fatalf("GET /: %v", err)
	}
	_ = resp.Body.Close()
	if cc := resp.Header.Get("Cache-Control"); cc != "no-store" {
		t.Errorf("page Cache-Control = %q, want no-store", cc)
	}
	if x := resp.Header.Get("X-Content-Type-Options"); x != "nosniff" {
		t.Errorf("page X-Content-Type-Options = %q, want nosniff", x)
	}
}

// TestHostileHostNeverReachesPage: the Host header is request data, so the
// page takes its origin from GOWSAY_PUBLIC_URL alone.
func TestHostileHostNeverReachesPage(t *testing.T) {
	for _, configured := range []string{"", "https://say.example.com"} {
		t.Run("public_url="+configured, func(t *testing.T) {
			t.Setenv("GOWSAY_PUBLIC_URL", configured)
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req.Host = "evil.example"
			w := httptest.NewRecorder()
			api.NewModule().Page()(w, req)

			body := w.Body.String()
			if strings.Contains(body, "evil.example") {
				t.Error("the request's Host reached the page")
			}
			if configured == "" {
				assertNoOriginTags(t, body)
			} else if !strings.Contains(body, `<link rel="canonical" href="https://say.example.com/">`) {
				t.Error("canonical is not the configured origin")
			}
		})
	}
}

// TestPageRefusesFraming: the page carries a live input; no other origin may
// frame it.
func TestPageRefusesFraming(t *testing.T) {
	srv := newPageServer(t)
	resp, err := srv.Client().Get(srv.URL + "/")
	if err != nil {
		t.Fatalf("GET /: %v", err)
	}
	_ = resp.Body.Close()
	if csp := resp.Header.Get("Content-Security-Policy"); csp != "frame-ancestors 'none'" {
		t.Errorf("page Content-Security-Policy = %q, want frame-ancestors 'none'", csp)
	}
}

// TestJSONNosniff: every JSON response, errors included, pins its content type.
func TestJSONNosniff(t *testing.T) {
	srv := newPageServer(t)
	for _, path := range []string{"/api/moo?text=moo", "/api/moo", "/api/cows", "/api/moods", "/health"} {
		resp, err := srv.Client().Get(srv.URL + path)
		if err != nil {
			t.Fatalf("GET %s: %v", path, err)
		}
		_ = resp.Body.Close()
		if x := resp.Header.Get("X-Content-Type-Options"); x != "nosniff" {
			t.Errorf("%s (%d) X-Content-Type-Options = %q, want nosniff", path, resp.StatusCode, x)
		}
	}
}

// TestPageEmitsCols: the sizing rule is the invariant the first paint and the
// first keystroke share. The default page renders at 40 columns, and no art
// line is wider than 44, so --cols is 44.
func TestPageEmitsCols(t *testing.T) {
	srv := newPageServer(t)
	body := fetchPage(t, srv, srv.URL+"/")
	if !strings.Contains(body, `style="--cols: 44"`) {
		t.Error("the page does not emit --cols 44 for the default art")
	}
}

// TestRejectedPublicURLIsNotLogged: the value is often rejected because it
// carries credentials, so it must not reach the log either.
func TestRejectedPublicURLIsNotLogged(t *testing.T) {
	var buf bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, nil)))
	defer slog.SetDefault(old)

	t.Setenv("GOWSAY_PUBLIC_URL", "https://svc:hunter2@say.example.com")
	api.NewModule()

	if strings.Contains(buf.String(), "hunter2") {
		t.Error("the rejected GOWSAY_PUBLIC_URL was logged")
	}
}

// TestAssetHandlerFailsClosed: the route table only registers published names,
// so this branch is reachable only by a direct handler call — which is exactly
// how the guard is tested.
func TestAssetHandlerFailsClosed(t *testing.T) {
	w := httptest.NewRecorder()
	api.NewModule().Asset("nope.png")(w, httptest.NewRequest(http.MethodGet, "/nope.png", nil))
	if w.Code != http.StatusNotFound {
		t.Errorf("Asset(nope.png) = %d, want 404", w.Code)
	}
}

// TestEntryFirst: the page's whole job is the input, so nothing focusable
// precedes it and nothing reorders it visually.
func TestEntryFirst(t *testing.T) {
	srv := newPageServer(t)
	body := fetchPage(t, srv, srv.URL+"/")
	iText := strings.Index(body, "<textarea")
	iButton := strings.Index(body, "<button")
	iLink := strings.Index(body, "<a ")
	if iText < 0 {
		t.Fatal("page has no textarea")
	}
	for name, i := range map[string]int{"button": iButton, "link": iLink} {
		if i >= 0 && i < iText {
			t.Errorf("a %s precedes the message field", name)
		}
	}
	if m := positiveTabIndex.FindString(body); m != "" {
		t.Errorf("page sets a positive tabindex: %q", m)
	}
}

var positiveTabIndex = regexp.MustCompile(`tabindex="[1-9]`)

func TestPageAccessibilityText(t *testing.T) {
	srv := newPageServer(t)
	body := fetchPage(t, srv, srv.URL+"/?t=hello&a=think")

	i := strings.Index(body, `id="art"`)
	if i < 0 {
		t.Fatal("page has no art element")
	}
	start := strings.LastIndex(body[:i], "<pre")
	if start < 0 {
		t.Fatal("the art element is not a <pre>")
	}
	end := start + strings.IndexByte(body[start:], '>')
	if tag := body[start:end]; !strings.Contains(tag, `aria-hidden="true"`) {
		t.Errorf("art element is not aria-hidden: %q", tag)
	}

	if !strings.Contains(body, `<p class="sr" id="said">a cow thinks: hello`) {
		t.Error("the art has no static text equivalent in reading order")
	}
	for _, want := range []string{
		`role="status" aria-live="polite"`,
		`id="capnote" role="alert"`,
		`aria-label="message"`,
		"<noscript>",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("page is missing %q", want)
		}
	}
}

// TestPageAlertIsVisible: the page writes every error (a rejected message,
// copy, share) to #alert; the sr class would hide them from sighted users.
func TestPageAlertIsVisible(t *testing.T) {
	srv := newPageServer(t)
	body := fetchPage(t, srv, srv.URL+"/")

	m := regexp.MustCompile(`<p id="alert" class="([^"]*)" role="alert">`).FindStringSubmatch(body)
	if m == nil {
		t.Fatal("page has no #alert with a class and the alert role")
	}
	for _, c := range strings.Fields(m[1]) {
		if c == "sr" {
			t.Errorf("#alert is screen-reader-only: class %q", m[1])
		}
	}
}

func TestPageArtCarriesNoLiveMarkup(t *testing.T) {
	srv := newPageServer(t)
	body := fetchPage(t, srv, srv.URL+"/?t=%3Cscript%3Ealert(1)%3C%2Fscript%3E")

	art := artOf(t, body)
	if strings.Contains(art, "<script") {
		t.Errorf("art contains a live element: %q", art)
	}
	if !strings.Contains(art, "&lt;script&gt;") {
		t.Errorf("art does not carry the escaped text: %q", art)
	}

	// The document's only script element is the injected client, and only
	// that one: an art value reaching the parser would add a second.
	if n := strings.Count(body, "<script>"); n != 1 {
		t.Errorf("document has %d <script> elements, want 1", n)
	}
	if n := strings.Count(body, "</script>"); n != 1 {
		t.Errorf("document has %d </script> elements, want 1", n)
	}
}

// TestPageKeepsLeadingNewline: the HTML parser drops one newline directly
// after a <textarea> start tag, so the template emits one there and a link's
// own leading newline survives into the field.
func TestPageKeepsLeadingNewline(t *testing.T) {
	srv := newPageServer(t)
	tests := []struct{ query, want string }{
		{"%0Afoo", "autocomplete=\"off\">\n\nfoo</textarea>"},
		{"foo", "autocomplete=\"off\">\nfoo</textarea>"},
	}
	for _, tt := range tests {
		t.Run(tt.query, func(t *testing.T) {
			body := fetchPage(t, srv, srv.URL+"/?t="+tt.query)
			if !strings.Contains(body, tt.want) {
				t.Errorf("field does not hold %q", tt.want)
			}
		})
	}
}
