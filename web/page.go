package web

import (
	"bytes"
	"embed"
	"html/template"
)

//go:embed page.html
var pageFS embed.FS

// Parsed once at start-up. A parse error is a build error: the template is
// embedded, so it cannot change under a running binary.
var pageTmpl = template.Must(template.ParseFS(pageFS, "page.html"))

// PageData is everything the page renders on the server.
//
// Art is a plain string, never template.HTML: it carries the query's text, and
// html/template escaping it is the whole point. CSS and JS, when they arrive,
// are template.CSS and template.JS so a literal {{ in a script cannot be parsed
// as a template action.
type PageData struct {
	Version string
	Columns int
	Text    string
	Cow     string
	Mood    string
	Action  string
	Art     string
}

// Page renders the document.
func Page(d PageData) ([]byte, error) {
	var buf bytes.Buffer
	if err := pageTmpl.Execute(&buf, d); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
