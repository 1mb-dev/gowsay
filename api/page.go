package api

import (
	"net/http"
	"strings"

	"github.com/1mb-dev/gowsay/v3/cow"
	"github.com/1mb-dev/gowsay/v3/web"
)

// defaultText is the page's empty state: the cow says moo. before anyone types.
const defaultText = "moo."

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
			Origin:  m.publicURL,
			Cap:     maxInputBytes,
			Default: defaultText,
		})
		if err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		// The document echoes the request's text: no shared cache may carry it.
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Content-Security-Policy", "frame-ancestors 'none'")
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
