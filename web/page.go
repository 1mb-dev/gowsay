package web

import (
	"bytes"
	"embed"
	"html/template"
	"strconv"
	"strings"
)

//go:embed page.html static/*
var pageFS embed.FS

const (
	cssFile = "static/page.css"
	jsFile  = "static/page.js"
)

// Parsed once at start-up. A parse error is a build error: the template is
// embedded, so it cannot change under a running binary.
var pageTmpl = template.Must(template.New("page.html").
	Funcs(template.FuncMap{"commas": commas}).
	ParseFS(pageFS, "page.html"))

// commas groups an integer with thousands separators, so the cap notice reads
// 8,192 rather than 8192.
func commas(n int) string {
	s := strconv.Itoa(n)
	var b strings.Builder
	for i, c := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(c)
	}
	return b.String()
}

// PageData is everything the page renders on the server.
//
// Art is a plain string, never template.HTML: it carries the query's text, and
// html/template escaping it is the whole point. CSS and JS are template.CSS and
// template.JS, so a literal {{ in the script is never parsed as an action.
type PageData struct {
	Columns int    // the width the server renders at
	Text    string // the raw ?t; empty renders the field empty
	Said    string // the message the cow is saying, for the reading-order equivalent
	Cow     string
	Mood    string
	Action  string
	Art     string
	Origin  string // absolute origin, no trailing slash; empty omits canonical and og:*
	Cap     int    // the input cap, so the client does not keep a copy
	Default string // the empty-state line, so the client does not keep a copy

	// Filled by Page.
	Cols int
	CSS  template.CSS
	JS   template.JS
}

// Page renders the document. It is one response: the stylesheet and the client
// are injected into it rather than fetched, so the first paint needs no
// sub-resource request.
func Page(d PageData) ([]byte, error) {
	css, err := pageFS.ReadFile(cssFile)
	if err != nil {
		return nil, err
	}
	js, err := pageFS.ReadFile(jsFile)
	if err != nil {
		return nil, err
	}

	d.CSS = template.CSS(css)
	d.JS = template.JS(js)
	d.Cols = artColumns(d.Columns, d.Art)

	var buf bytes.Buffer
	if err := pageTmpl.Execute(&buf, d); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// artColumns is the width the art's type size is computed against: the balloon
// is at most columns + 4 wide, and only a cow wider than the bubble (the turtle
// is 76 cells) sets it higher. Neither the viewport nor the message length moves
// it, so the cow cannot rescale between first paint and the first keystroke.
func artColumns(columns int, art string) int {
	cols := columns + 4
	for line := range strings.SplitSeq(art, "\n") {
		if n := len([]rune(line)); n > cols {
			cols = n
		}
	}
	return cols
}
