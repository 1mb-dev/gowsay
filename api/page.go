package api

import (
	"net/http"

	"github.com/1mb-dev/gowsay/v2/cow"
	"github.com/1mb-dev/gowsay/v2/web"
)

// defaultText is the page's empty state: the cow says moo. before anyone types.
const defaultText = "moo."

// Page serves the server-rendered document.
//
// Query values naming a cow, mood or action that does not exist fall back to
// the default instead of returning 400: this is a page, and a shared link
// should still show a cow.
func (m *Module) Page(version string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()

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

		text := q.Get("t")
		if text == "" {
			text = defaultText
		}

		body, err := web.Page(web.PageData{
			Version: version,
			Columns: m.columns,
			Text:    text,
			Cow:     cowName,
			Mood:    mood,
			Action:  action,
			Art:     cow.Render([]string{text}, cowName, mood, action, m.columns),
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
