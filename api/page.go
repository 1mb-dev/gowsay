package api

import (
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/1mb-dev/gowsay/v3/cow"
	"github.com/1mb-dev/gowsay/v3/web"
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

// validHost reports whether host round-trips through url.Parse as a bare
// authority (no userinfo or path) whose port, if any, is 1-65535; an empty
// port (`host:`) is kept. It is not a DNS-name or IP check: `a'b` and `::1`
// pass.
func validHost(host string) bool {
	if host == "" || len(host) > 255 {
		return false
	}
	u, err := url.Parse("http://" + host + "/")
	if err != nil || u.Host != host || u.Path != "/" || u.User != nil {
		return false
	}
	if p := u.Port(); p != "" {
		n, err := strconv.Atoi(p)
		return err == nil && n >= 1 && n <= 65535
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
		if said != defaultText {
			select {
			case pageSlots <- struct{}{}:
				defer func() { <-pageSlots }()
				// A shared link can ask for a balloon past the limits; it
				// renders defaultText instead of an error page.
				if balloonError(said, columns) != "" {
					said = defaultText
				}
			default:
				said = defaultText
			}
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
			Default: defaultText,
		})
		if err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		// The document echoes the request's text and, without a configured
		// origin, its host: no shared cache may carry it across a host.
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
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
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(data)
	}
}
