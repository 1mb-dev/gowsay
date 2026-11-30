package api

import (
	"fmt"
	"html"
	"net/http"
	"strings"

	"github.com/1mb-dev/gowsay/v2/cow"
	"github.com/1mb-dev/gowsay/v2/web"
)

// defaultText is the page's empty state: the cow says moo. before anyone types.
const defaultText = "moo."

// origin is the absolute origin this request was served under. A configured
// GOWSAY_PUBLIC_URL wins; otherwise the request's own host and the connection's
// scheme decide, so a self-hosted binary advertises itself. A TLS-terminating
// proxy must set GOWSAY_PUBLIC_URL: X-Forwarded-* is client-supplied here and
// is not trusted.
func (m *Module) origin(r *http.Request) string {
	if m.publicURL != "" {
		return m.publicURL
	}
	host := r.Host
	if !validHost(host) {
		host = "localhost"
	}
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	return scheme + "://" + host
}

// validHost accepts a DNS name, IPv4 address or bracketed IPv6, with an
// optional port. Anything else is not a host and never reaches a URL.
func validHost(host string) bool {
	if host == "" || len(host) > 255 {
		return false
	}
	for _, c := range host {
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9',
			c == '.', c == '-', c == ':', c == '[', c == ']':
		default:
			return false
		}
	}
	return true
}

// Page serves the server-rendered document.
//
// Query values naming a cow, mood or action that does not exist fall back to
// the default instead of returning 400: this is a page, and a shared link
// should still show a cow.
func (m *Module) Page() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()

		// The renderer clamps the configured width; the page must size the art
		// against the width it actually renders at, or an out-of-range
		// GOWSAY_COLUMNS yields an art far narrower than its --cols.
		columns := cow.ClampColumns(m.columns)

		cowName := q.Get("c")
		if !cow.Exists(cowName) {
			cowName = "default"
		}

		mood := q.Get("m")
		if !cow.MoodExists(mood) {
			mood = ""
		}

		action := q.Get("a")
		if action != cow.ActionSay && action != cow.ActionThink {
			action = cow.ActionSay
		}

		// Clamped on the same boundary the page enforces: a shared link can
		// carry more than the page will send, and the URL is attacker-shaped.
		text := clampBytes(normalizeText(q.Get("t")), maxInputBytes)
		said := text
		if strings.TrimSpace(said) == "" {
			said = defaultText
		}

		body, err := web.Page(web.PageData{
			Columns: columns,
			Text:    text,
			Said:    said,
			Cow:     cowName,
			Mood:    mood,
			Action:  action,
			Art:     cow.Render([]string{said}, cowName, mood, action, columns),
			Origin:  m.origin(r),
			Cap:     maxInputBytes,
		})
		if err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(body)
	}
}

// Asset serves one embedded site asset on the exact route that names it. The
// name is a key into web's published set, so the request cannot reach a path
// the build did not embed.
func (m *Module) Asset(name string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		data, contentType, ok := web.Asset(name)
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", contentType)
		w.Header().Set("Cache-Control", "public, max-age=86400")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(data)
	}
}

// originCache is no-store while the body depends on the request's host, so a
// shared cache cannot serve one host's crawler files under another.
func (m *Module) originCache() string {
	if m.publicURL != "" {
		return "public, max-age=86400"
	}
	return "no-store"
}

// Robots is per-host, so it is rendered from the request's origin rather than
// served as a fixed file.
func (m *Module) Robots() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("Cache-Control", m.originCache())
		_, _ = fmt.Fprintf(w, "User-agent: *\nAllow: /\n\nSitemap: %s/sitemap.xml\n", m.origin(r))
	}
}

// Sitemap lists the one page under the same origin.
func (m *Module) Sitemap() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/xml; charset=utf-8")
		w.Header().Set("Cache-Control", m.originCache())
		_, _ = fmt.Fprintf(w, `<?xml version="1.0" encoding="UTF-8"?>
<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">
  <url><loc>%s/</loc></url>
</urlset>
`, html.EscapeString(m.origin(r)))
	}
}
