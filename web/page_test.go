package web

import (
	"encoding/binary"
	"encoding/json"
	"math"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

func readFile(t *testing.T, name string) string {
	t.Helper()
	b, err := pageFS.ReadFile(name)
	if err != nil {
		t.Fatalf("read %s: %v", name, err)
	}
	return string(b)
}

func stylesheet(t *testing.T) string { return readFile(t, cssFile) }

var motionRe = regexp.MustCompile(`\btransition\b|\banimation\b|@keyframes|\bscroll-behavior\b|scrollIntoView`)

// TestNoMotion: the page has no authored motion. The caret and the discrete
// state swaps are the only movement, so there is nothing for a reduced-motion
// query to disable — which is the point.
func TestNoMotion(t *testing.T) {
	for _, f := range []struct{ name, src string }{
		{cssFile, stylesheet(t)},
		{jsFile, readFile(t, jsFile)},
	} {
		// \b keeps "overscroll-behavior" from counting as "scroll-behavior".
		if loc := motionRe.FindString(f.src); loc != "" {
			t.Errorf("%s contains %q", f.name, loc)
		}
	}
}

// TestNoOpacity: dim text is a token, not a multiplied one. An opacity halves a
// measured ratio without the contrast table noticing.
func TestNoOpacity(t *testing.T) {
	for _, f := range []struct{ name, src string }{
		{cssFile, stylesheet(t)},
		{jsFile, readFile(t, jsFile)},
	} {
		if strings.Contains(f.src, "opacity") {
			t.Errorf("%s sets opacity", f.name)
		}
	}
}

// TestNoWebfonts: the page sets type in the visitor's own mono. A negative byte
// guard — it proves absence in what we serve, not what the OS resolves.
func TestNoWebfonts(t *testing.T) {
	src := stylesheet(t)
	if !strings.Contains(src, "monospace") {
		t.Error("the font stack does not end in a generic monospace")
	}
	for _, want := range []string{"@font-face", "fonts.googleapis", "fonts.gstatic", ".woff", "font-display"} {
		if strings.Contains(src, want) {
			t.Errorf("stylesheet contains %q", want)
		}
	}
}

// TestCapIsServerRendered: the page's byte cap and empty-state line have one
// source, the server. A literal in the client is the copy that drifts.
func TestCapIsServerRendered(t *testing.T) {
	js := readFile(t, jsFile)
	if !strings.Contains(js, "main.dataset.cap") {
		t.Error("the client does not read the cap from the page")
	}
	if !strings.Contains(js, "main.dataset.default") {
		t.Error("the client does not read the empty state from the page")
	}
	if strings.Contains(js, "8192") || strings.Contains(js, `"moo."`) {
		t.Error("the client carries a copy of a server constant")
	}
}

// TestArtColumns: the sizing rule the first paint and the first keystroke share.
// A drift here rescales the cow on the first keystroke and nothing else sees it.
func TestArtColumns(t *testing.T) {
	if got := artColumns(40, "short"); got != 44 {
		t.Errorf("artColumns(40, short) = %d, want 44", got)
	}
	turtle := strings.Repeat("x", 76)
	if got := artColumns(40, turtle); got != 76 {
		t.Errorf("artColumns(40, 76-wide) = %d, want 76", got)
	}
	if got := artColumns(500, "short"); got != 504 {
		t.Errorf("artColumns(500, short) = %d, want 504", got)
	}
}

// TestAssetGeometry: the share card and touch icon are declared at fixed sizes;
// a wrong-size file would otherwise ship green.
func TestAssetGeometry(t *testing.T) {
	for _, tt := range []struct {
		name string
		w, h int
	}{
		{"og.png", 1200, 630},
		{"apple-touch-icon.png", 180, 180},
		{"icon-192.png", 192, 192},
		{"icon-512.png", 512, 512},
	} {
		data, _, ok := Asset(tt.name)
		if !ok {
			t.Fatalf("no %s", tt.name)
		}
		if w, h := pngSize(t, data); w != tt.w || h != tt.h {
			t.Errorf("%s is %dx%d, want %dx%d", tt.name, w, h, tt.w, tt.h)
		}
	}

	ico, _, ok := Asset("favicon.ico")
	if !ok || len(ico) < 6 {
		t.Fatal("no favicon.ico")
	}
	if n := int(binary.LittleEndian.Uint16(ico[4:6])); n != 2 {
		t.Errorf("favicon.ico has %d images, want 2", n)
	}
	for i, want := range []byte{16, 32} {
		off := 6 + 16*i
		if off >= len(ico) || ico[off] != want || ico[off+1] != want {
			t.Errorf("favicon.ico entry %d is not %dx%d", i, want, want)
		}
	}
}

// TestNoStorage: the page keeps no preference; the URL and the OS theme are the
// only state.
func TestNoStorage(t *testing.T) {
	for _, name := range []string{jsFile, cssFile} {
		src := readFile(t, name)
		for _, want := range []string{"localStorage", "sessionStorage", "indexedDB", "document.cookie"} {
			if strings.Contains(src, want) {
				t.Errorf("%s uses %s", name, want)
			}
		}
	}
}

// focusable is every element on the page that can take focus. Each needs a
// :focus-visible rule; a suppression without one is the defect.
var focusable = []string{"button", "textarea", "input", "summary", "a"}

func TestFocusRing(t *testing.T) {
	src := stylesheet(t)
	for _, el := range focusable {
		if !hasFocusRule(src, el) {
			t.Errorf("no :focus-visible rule for %s: the element can be focused with no visible ring", el)
		}
	}
}

// hasFocusRule reports whether some :focus-visible rule's selector names el.
func hasFocusRule(src, el string) bool {
	for i := 0; ; {
		k := strings.Index(src[i:], ":focus-visible")
		if k < 0 {
			return false
		}
		pos := i + k
		start := strings.LastIndexAny(src[:pos], "{};") + 1
		for _, tok := range strings.FieldsFunc(src[start:pos], func(r rune) bool {
			return r < 'a' || r > 'z'
		}) {
			if tok == el {
				return true
			}
		}
		i = pos + 1
	}
}

type rgb struct{ r, g, b float64 }

func parseHex(s string) (rgb, bool) {
	s = strings.TrimSpace(s)
	if len(s) != 7 || s[0] != '#' {
		return rgb{}, false
	}
	v, err := strconv.ParseUint(s[1:], 16, 32)
	if err != nil {
		return rgb{}, false
	}
	return rgb{
		r: float64(v>>16&0xff) / 255,
		g: float64(v>>8&0xff) / 255,
		b: float64(v&0xff) / 255,
	}, true
}

func channel(c float64) float64 {
	if c <= 0.03928 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func luminance(c rgb) float64 {
	return 0.2126*channel(c.r) + 0.7152*channel(c.g) + 0.0722*channel(c.b)
}

func contrast(a, b rgb) float64 {
	la, lb := luminance(a), luminance(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}

// theme maps a CSS custom property to its declared value, var() aliases kept
// as written so they can be resolved against the same theme.
type theme map[string]string

func parseDecls(block string) theme {
	th := theme{}
	for decl := range strings.SplitSeq(block, ";") {
		name, val, ok := strings.Cut(decl, ":")
		name = strings.TrimSpace(name)
		if !ok || !strings.HasPrefix(name, "--") {
			continue
		}
		th[name] = strings.TrimSpace(val)
	}
	return th
}

// parseRoots returns the :root blocks in source order: dark first, the light
// media-query block second.
func parseRoots(src string) []theme {
	var out []theme
	for {
		i := strings.Index(src, ":root")
		if i < 0 {
			break
		}
		src = src[i:]
		j := strings.IndexByte(src, '}')
		if j < 0 {
			break
		}
		out = append(out, parseDecls(src[:j]))
		src = src[j:]
	}
	return out
}

// color resolves a token through its var() aliases and returns its value.
func (th theme) color(name string) (rgb, bool) {
	v, ok := th[name]
	for depth := 0; ok && depth < 8; depth++ {
		inner, isVar := strings.CutPrefix(v, "var(")
		if !isVar {
			break
		}
		v, ok = th[strings.TrimSuffix(inner, ")")]
	}
	return parseHex(v)
}

// contrastPairs is every pair the design uses. Text is 4.5:1; a functional edge
// is 3:1.
var contrastPairs = []struct {
	fg, bg string
	min    float64
}{
	{"--ink", "--bg", 4.5},
	{"--dim", "--bg", 4.5},
	{"--line", "--bg", 3.0},
	{"--accent-fg", "--accent-bg", 4.5},
	{"--ink", "--surface", 4.5},
	{"--dim", "--surface", 4.5},
	{"--line", "--surface", 3.0},
}

func checkTheme(t *testing.T, name string, th theme) {
	t.Helper()
	for token, v := range th {
		c, ok := parseHex(v)
		if !ok {
			continue // an alias; its value is checked through the pairs
		}
		if c.r != c.g || c.g != c.b {
			t.Errorf("%s %s = %s is not neutral", name, token, v)
		}
	}
	for _, p := range contrastPairs {
		fg, okFG := th.color(p.fg)
		bg, okBG := th.color(p.bg)
		if !okFG || !okBG {
			t.Errorf("%s: cannot resolve %s or %s", name, p.fg, p.bg)
			continue
		}
		if got := contrast(fg, bg); got < p.min {
			t.Errorf("%s: %s on %s = %.2f:1, want >= %.1f", name, p.fg, p.bg, got, p.min)
		}
	}
}

// themes returns the dark palette and the light one layered over it: the light
// block redefines only the tokens it changes and inherits the rest.
func themes(t *testing.T) (theme, theme) {
	t.Helper()
	blocks := parseRoots(stylesheet(t))
	if len(blocks) != 2 {
		t.Fatalf("found %d :root blocks, want 2 (dark, then the light media block)", len(blocks))
	}
	dark := blocks[0]
	light := theme{}
	for name, v := range dark {
		light[name] = v
	}
	for name, v := range blocks[1] {
		light[name] = v
	}
	return dark, light
}

func TestContrastTokens(t *testing.T) {
	dark, light := themes(t)
	checkTheme(t, "dark", dark)
	checkTheme(t, "light", light)
}

// TestContrastTokenFixture proves the check can fail: the same value must fail
// against the dark field and pass against the light one, so both blocks are
// read and the ratio really is computed.
func TestContrastTokenFixture(t *testing.T) {
	dark, light := themes(t)
	dark["--dim"] = "#737373"
	light["--dim"] = "#737373"

	if got := ratioOf(t, dark, "--dim", "--bg"); got >= 4.5 {
		t.Errorf("fixture on dark = %.2f:1, want < 4.5: the check cannot see a failing token", got)
	}
	if got := ratioOf(t, light, "--dim", "--bg"); got < 4.5 {
		t.Errorf("fixture on light = %.2f:1, want >= 4.5: the light block is not being read", got)
	}
}

func ratioOf(t *testing.T, th theme, fg, bg string) float64 {
	t.Helper()
	a, okA := th.color(fg)
	b, okB := th.color(bg)
	if !okA || !okB {
		t.Fatalf("cannot resolve %s or %s", fg, bg)
	}
	return contrast(a, b)
}

// TestAssetsEmbedded: every name in the published set resolves to bytes, and a
// name outside it does not resolve at all.
func TestAssetsEmbedded(t *testing.T) {
	for _, name := range AssetNames() {
		data, contentType, ok := Asset(name)
		if !ok || len(data) == 0 || contentType == "" {
			t.Errorf("asset %q does not resolve", name)
		}
	}
	for _, name := range []string{"../page.html", "static/page.css", "nope.png", ""} {
		if _, _, ok := Asset(name); ok {
			t.Errorf("Asset(%q) resolved outside the published set", name)
		}
	}
}

// TestManifest: the manifest parses and every icon it names is a published
// asset of the declared size.
func TestManifest(t *testing.T) {
	data, _, ok := Asset("site.webmanifest")
	if !ok {
		t.Fatal("no manifest")
	}
	var m struct {
		Name       string `json:"name"`
		ShortName  string `json:"short_name"`
		StartURL   string `json:"start_url"`
		ThemeColor string `json:"theme_color"`
		Icons      []struct {
			Src     string `json:"src"`
			Sizes   string `json:"sizes"`
			Type    string `json:"type"`
			Purpose string `json:"purpose"`
		} `json:"icons"`
	}
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatalf("manifest is not JSON: %v", err)
	}
	if m.Name == "" || m.ShortName == "" || m.StartURL != "/" || m.ThemeColor == "" {
		t.Errorf("manifest is incomplete: %+v", m)
	}
	if len(m.Icons) == 0 {
		t.Fatal("manifest lists no icons")
	}
	for _, icon := range m.Icons {
		name := strings.TrimPrefix(icon.Src, "/")
		img, _, ok := Asset(name)
		if !ok {
			t.Errorf("manifest icon %q is not a published asset", icon.Src)
			continue
		}
		w, h := pngSize(t, img)
		if want := strconv.Itoa(w) + "x" + strconv.Itoa(h); icon.Sizes != want {
			t.Errorf("icon %q declares %s but is %s", icon.Src, icon.Sizes, want)
		}
		if icon.Type != "image/png" {
			t.Errorf("icon %q has type %q", icon.Src, icon.Type)
		}
	}
}

// pngSize reads a PNG's IHDR width and height.
func pngSize(t *testing.T, data []byte) (int, int) {
	t.Helper()
	if len(data) < 24 || string(data[1:4]) != "PNG" || string(data[12:16]) != "IHDR" {
		t.Fatal("not a PNG")
	}
	return int(binary.BigEndian.Uint32(data[16:20])), int(binary.BigEndian.Uint32(data[20:24]))
}

// TestFaviconMonochrome: the page has no hue, so its icon cannot be the one
// colored thing it ships.
var hexColor = regexp.MustCompile(`#[0-9a-fA-F]{6}\b`)

func TestFaviconMonochrome(t *testing.T) {
	for _, name := range []string{"favicon.svg", "site.webmanifest"} {
		data, _, ok := Asset(name)
		if !ok {
			t.Fatalf("no %s", name)
		}
		for _, h := range hexColor.FindAllString(string(data), -1) {
			c, ok := parseHex(h)
			if !ok {
				t.Errorf("%s: %q is not a hex colour", name, h)
				continue
			}
			if c.r != c.g || c.g != c.b {
				t.Errorf("%s: %s is not neutral", name, h)
			}
		}
	}
}
