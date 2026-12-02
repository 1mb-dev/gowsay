package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"mime"
	"net/http"
	"sort"
	"strconv"

	"github.com/1mb-dev/gowsay/v3/cow"
)

// MooRequest represents a request to generate cowsay
type MooRequest struct {
	Text    string `json:"text"`
	Cow     string `json:"cow,omitempty"`
	Mood    string `json:"mood,omitempty"`
	Action  string `json:"action,omitempty"`
	Columns int    `json:"columns,omitempty"`
}

// MooResponse represents the cowsay output
type MooResponse struct {
	Output string `json:"output"`
}

// ErrorResponse represents an error response
type ErrorResponse struct {
	Error string `json:"error"`
}

// HealthResponse represents health check response
type HealthResponse struct {
	Status  string `json:"status"`
	Version string `json:"version"`
	Say     string `json:"say"`
}

// parseForm parses the request body for its content type. ParseMultipartForm
// returns ErrNotMultipart for urlencoded bodies before surfacing the form error,
// so urlencoded and multipart are dispatched explicitly.
func parseForm(r *http.Request) error {
	mediaType, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if mediaType == "multipart/form-data" {
		return r.ParseMultipartForm(maxRequestBodyBytes)
	}
	return r.ParseForm()
}

// APIMoo handles /api/moo endpoint - accepts both JSON and query params
func (m *Module) APIMoo(w http.ResponseWriter, r *http.Request) {
	var req MooRequest

	if r.ContentLength > maxRequestBodyBytes {
		writeJSONError(w, "request body too large", http.StatusRequestEntityTooLarge)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxRequestBodyBytes)

	mediaType, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))

	// Try to parse JSON body first
	if mediaType == "application/json" && r.Method == "POST" {
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			var maxErr *http.MaxBytesError
			if errors.As(err, &maxErr) {
				writeJSONError(w, "request body too large", http.StatusRequestEntityTooLarge)
				return
			}
			writeJSONError(w, "Invalid JSON", http.StatusBadRequest)
			return
		}
	} else {
		// Fall back to query parameters or form data
		if err := parseForm(r); err != nil {
			var maxErr *http.MaxBytesError
			if errors.As(err, &maxErr) {
				writeJSONError(w, "request body too large", http.StatusRequestEntityTooLarge)
				return
			}
			writeJSONError(w, "bad request", http.StatusBadRequest)
			return
		}
		// The reader above caps a body; only a query-sourced value can exceed
		// the page's limit. Normalise first: the cap applies to what renders,
		// and normalisation changes length in either direction.
		if _, inBody := r.PostForm[fieldText]; !inBody &&
			len(normalizeText(r.URL.Query().Get(fieldText))) > maxInputBytes {
			writeJSONError(w,
				fmt.Sprintf("text in the query is limited to %d bytes; send larger text in a POST body", maxInputBytes),
				http.StatusRequestEntityTooLarge)
			return
		}
		req.Text = r.FormValue("text")
		req.Cow = r.FormValue("cow")
		req.Mood = r.FormValue("mood")
		req.Action = r.FormValue("action")
		if colStr := r.FormValue("columns"); colStr != "" {
			if col, err := strconv.Atoi(colStr); err == nil && col > 0 {
				req.Columns = col
			}
		}
	}

	// Set defaults
	if req.Cow == "" {
		req.Cow = "default"
	}
	if req.Action == "" {
		req.Action = cow.ActionSay
	}
	if req.Columns <= 0 {
		req.Columns = m.columns
	}

	// Handle random
	if req.Cow == "random" {
		req.Cow = cow.RandomCow()
	}
	if req.Mood == "random" {
		req.Mood = cow.RandomMood()
	}

	req.Text = normalizeText(req.Text)

	// Validate
	if req.Text == "" {
		writeJSONError(w, "text parameter is required", http.StatusBadRequest)
		return
	}
	if len(req.Text) > maxInputBytes && req.Columns < minColumnsForLargeBody {
		writeJSONError(w,
			fmt.Sprintf("columns must be at least %d for text over %d bytes", minColumnsForLargeBody, maxInputBytes),
			http.StatusBadRequest)
		return
	}
	if !cow.Exists(req.Cow) {
		writeJSONError(w, "unknown cow: GET /api/cows lists them", http.StatusBadRequest)
		return
	}
	if req.Mood != "" && !cow.MoodExists(req.Mood) {
		writeJSONError(w, "unknown mood: GET /api/moods lists them", http.StatusBadRequest)
		return
	}
	if req.Action != cow.ActionSay && req.Action != cow.ActionThink {
		req.Action = cow.ActionSay
	}

	if msg := balloonError(req.Text, req.Columns); msg != "" {
		writeJSONError(w, msg, http.StatusBadRequest)
		return
	}

	// Acquire after validation so a bad request gets its 400; release after
	// the write so a slow reader holds its slot.
	select {
	case mooSlots <- struct{}{}:
		defer func() { <-mooSlots }()
	default:
		w.Header().Set("Retry-After", "1")
		writeJSONError(w, "busy, retry shortly", http.StatusServiceUnavailable)
		return
	}

	output := cow.Render([]string{req.Text}, req.Cow, req.Mood, req.Action, req.Columns)
	writeJSON(w, MooResponse{Output: fmt.Sprintf("```\n%s\n```", output)}, http.StatusOK)
}

// APICows handles /api/cows endpoint - lists all available cows
func (m *Module) APICows(w http.ResponseWriter, r *http.Request) {
	cows := cow.List()
	sort.Strings(cows)
	writeJSON(w, map[string][]string{"cows": cows}, http.StatusOK)
}

// APIMoods handles /api/moods endpoint - lists all available moods
func (m *Module) APIMoods(w http.ResponseWriter, r *http.Request) {
	moods := cow.ListMoods()
	sort.Strings(moods)
	writeJSON(w, map[string][]string{"moods": moods}, http.StatusOK)
}

// Health handles /health endpoint
func Health(version, say string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, HealthResponse{Status: "ok", Version: version, Say: say}, http.StatusOK)
	}
}

func writeJSONError(w http.ResponseWriter, message string, statusCode int) {
	writeJSON(w, ErrorResponse{Error: message}, statusCode)
}

func writeJSON(w http.ResponseWriter, data interface{}, statusCode int) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(statusCode)
	_ = json.NewEncoder(w).Encode(data)
}
