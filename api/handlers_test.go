package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestAPIMoo(t *testing.T) {
	m := NewModule()

	tests := []struct {
		name       string
		method     string
		body       string
		query      string
		wantStatus int
		wantError  bool
	}{
		{
			name:       "valid JSON request",
			method:     "POST",
			body:       `{"text":"test","cow":"default","action":"say"}`,
			wantStatus: http.StatusOK,
			wantError:  false,
		},
		{
			name:       "valid query params",
			method:     "GET",
			query:      "?text=test&cow=default",
			wantStatus: http.StatusOK,
			wantError:  false,
		},
		{
			name:       "missing text",
			method:     "POST",
			body:       `{"cow":"default"}`,
			wantStatus: http.StatusBadRequest,
			wantError:  true,
		},
		{
			name:       "invalid cow",
			method:     "POST",
			body:       `{"text":"test","cow":"invalid"}`,
			wantStatus: http.StatusBadRequest,
			wantError:  true,
		},
		{
			name:       "invalid mood",
			method:     "POST",
			body:       `{"text":"test","mood":"invalid"}`,
			wantStatus: http.StatusBadRequest,
			wantError:  true,
		},
		{
			name:       "random cow and mood",
			method:     "POST",
			body:       `{"text":"test","cow":"random","mood":"random"}`,
			wantStatus: http.StatusOK,
			wantError:  false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var req *http.Request
			if tt.query != "" {
				req = httptest.NewRequest(tt.method, "/api/moo"+tt.query, nil)
			} else {
				req = httptest.NewRequest(tt.method, "/api/moo", strings.NewReader(tt.body))
				if tt.body != "" {
					req.Header.Set("Content-Type", "application/json")
				}
			}

			w := httptest.NewRecorder()
			m.APIMoo(w, req)

			if w.Code != tt.wantStatus {
				t.Errorf("status = %d, want %d", w.Code, tt.wantStatus)
			}

			if tt.wantError {
				var errResp ErrorResponse
				if err := json.NewDecoder(w.Body).Decode(&errResp); err != nil {
					t.Errorf("failed to decode error response: %v", err)
				}
				if errResp.Error == "" {
					t.Error("expected error message, got empty")
				}
			} else {
				var resp MooResponse
				if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
					t.Errorf("failed to decode response: %v", err)
				}
				if resp.Output == "" {
					t.Error("expected output, got empty")
				}
			}
		})
	}
}

// TestAPIMooDoesNotEchoNames: an unknown name in the error would come back
// JSON-escaped at up to six bytes a character.
func TestAPIMooDoesNotEchoNames(t *testing.T) {
	m := NewModule()
	for _, field := range []string{"cow", "mood"} {
		body, err := json.Marshal(map[string]string{"text": "hi", field: strings.Repeat("<", 8192)})
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest("POST", "/api/moo", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		m.APIMoo(w, req)
		if w.Code != http.StatusBadRequest || w.Body.Len() > 1024 {
			t.Errorf("%s: status %d, %d bytes; want 400 under 1 KiB", field, w.Code, w.Body.Len())
		}
	}
}

func TestAPICows(t *testing.T) {
	m := NewModule()
	req := httptest.NewRequest("GET", "/api/cows", nil)
	w := httptest.NewRecorder()

	m.APICows(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", w.Code, http.StatusOK)
	}

	var resp map[string][]string
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}

	cows, ok := resp["cows"]
	if !ok {
		t.Fatal("response missing 'cows' field")
	}

	if len(cows) < 40 {
		t.Errorf("expected at least 40 cows, got %d", len(cows))
	}
}

func TestAPIMoods(t *testing.T) {
	m := NewModule()
	req := httptest.NewRequest("GET", "/api/moods", nil)
	w := httptest.NewRecorder()

	m.APIMoods(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", w.Code, http.StatusOK)
	}

	var resp map[string][]string
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}

	moods, ok := resp["moods"]
	if !ok {
		t.Fatal("response missing 'moods' field")
	}

	if len(moods) < 5 {
		t.Errorf("expected at least 5 moods, got %d", len(moods))
	}
}

func TestHealth(t *testing.T) {
	handler := Health("test-version", "disabled")
	req := httptest.NewRequest("GET", "/health", nil)
	w := httptest.NewRecorder()

	handler(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", w.Code, http.StatusOK)
	}

	var resp HealthResponse
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}
	if resp.Say != "disabled" {
		t.Errorf("say = %q, want disabled", resp.Say)
	}

	if resp.Status != "ok" {
		t.Errorf("status = %s, want ok", resp.Status)
	}

	if resp.Version != "test-version" {
		t.Errorf("version = %s, want test-version", resp.Version)
	}
}

func TestCORS(t *testing.T) {
	handler := CORS(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	tests := []struct {
		name   string
		method string
	}{
		{"OPTIONS request", "OPTIONS"},
		{"GET request", "GET"},
		{"POST request", "POST"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(tt.method, "/", nil)
			w := httptest.NewRecorder()

			handler(w, req)

			if got := w.Header().Get("Access-Control-Allow-Origin"); got != "*" {
				t.Errorf("CORS origin = %s, want *", got)
			}

			if got := w.Header().Get("Access-Control-Allow-Headers"); got != "Content-Type" {
				t.Errorf("CORS allow-headers = %q, want Content-Type", got)
			}

			if got := w.Header().Get("Access-Control-Expose-Headers"); got != "Retry-After" {
				t.Errorf("CORS expose-headers = %q, want Retry-After", got)
			}

			if tt.method == "OPTIONS" {
				if w.Code != http.StatusOK {
					t.Errorf("OPTIONS status = %d, want %d", w.Code, http.StatusOK)
				}
			}
		})
	}
}

// Edge case and concurrency tests

func TestAPIMoo_JSONContentTypeWithCharset(t *testing.T) {
	m := NewModule()
	req := httptest.NewRequest("POST", "/api/moo", strings.NewReader(`{"text":"hello"}`))
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	w := httptest.NewRecorder()

	m.APIMoo(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", w.Code, http.StatusOK)
	}
}

func TestAPIMoo_RejectsOversizedQueryText(t *testing.T) {
	m := NewModule()
	q := url.QueryEscape(strings.Repeat("a", maxInputBytes+1))
	req := httptest.NewRequest("GET", "/api/moo?text="+q, nil)
	w := httptest.NewRecorder()

	m.APIMoo(w, req)

	if w.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("status = %d, want %d", w.Code, http.StatusRequestEntityTooLarge)
	}
}

func TestAPIMoo_RejectsOversizedQueryTextOnPost(t *testing.T) {
	m := NewModule()
	q := url.QueryEscape(strings.Repeat("a", maxInputBytes+1))
	req := httptest.NewRequest("POST", "/api/moo?text="+q, strings.NewReader("cow=default"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()

	m.APIMoo(w, req)

	if w.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("status = %d, want %d", w.Code, http.StatusRequestEntityTooLarge)
	}
}

func TestAPIMoo_AcceptsQueryTextAtTheLimit(t *testing.T) {
	m := NewModule()
	q := url.QueryEscape(strings.Repeat("a", maxInputBytes))
	req := httptest.NewRequest("GET", "/api/moo?text="+q, nil)
	w := httptest.NewRecorder()

	m.APIMoo(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", w.Code, http.StatusOK)
	}
}

func TestAPIMoo_IgnoresQueryTextOnJSONPost(t *testing.T) {
	m := NewModule()
	q := url.QueryEscape(strings.Repeat("a", maxInputBytes+1))
	req := httptest.NewRequest("POST", "/api/moo?text="+q, strings.NewReader(`{"text":"hi"}`))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	m.APIMoo(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", w.Code, http.StatusOK)
	}
}

func TestAPIMoo_PrefersFormBodyTextOverQuery(t *testing.T) {
	m := NewModule()
	q := url.QueryEscape(strings.Repeat("a", maxInputBytes+1))
	req := httptest.NewRequest("POST", "/api/moo?text="+q, strings.NewReader("text=hi"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()

	m.APIMoo(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", w.Code, http.StatusOK)
	}
}

func TestAPIMoo_EmptyBodyTextIsRequiredNotCapped(t *testing.T) {
	m := NewModule()
	q := url.QueryEscape(strings.Repeat("a", maxInputBytes+1))
	req := httptest.NewRequest("POST", "/api/moo?text="+q, strings.NewReader("text="))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()

	m.APIMoo(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want %d", w.Code, http.StatusBadRequest)
	}
}

func TestAPIMoo_CapsNormalizedQueryText(t *testing.T) {
	m := NewModule()
	// The decoded value is exactly at the limit, but each 0xFF is its own
	// invalid run and normalises to U+FFFD (3 bytes), doubling the text.
	req := httptest.NewRequest("GET", "/api/moo?text="+strings.Repeat("%FFa", maxInputBytes/2), nil)
	w := httptest.NewRecorder()

	m.APIMoo(w, req)

	if w.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("status = %d, want %d", w.Code, http.StatusRequestEntityTooLarge)
	}
}

func TestAPIMoo_RejectsOversizedBody(t *testing.T) {
	m := NewModule()
	body := fmt.Sprintf(`{"text":"%s"}`, strings.Repeat("a", maxRequestBodyBytes))
	req := httptest.NewRequest("POST", "/api/moo", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	m.APIMoo(w, req)

	if w.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("status = %d, want %d", w.Code, http.StatusRequestEntityTooLarge)
	}
}

func TestAPIMoo_RejectsOversizedChunkedBody(t *testing.T) {
	m := NewModule()
	body := fmt.Sprintf(`{"text":"%s"}`, strings.Repeat("a", maxRequestBodyBytes))
	req := httptest.NewRequest("POST", "/api/moo", strings.NewReader(body))
	req.ContentLength = -1
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	m.APIMoo(w, req)

	if w.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("status = %d, want %d", w.Code, http.StatusRequestEntityTooLarge)
	}
}

func TestAPIMoo_ChunkedFormOversized(t *testing.T) {
	m := NewModule()
	body := "text=" + strings.Repeat("a", maxRequestBodyBytes)
	req := httptest.NewRequest("POST", "/api/moo", strings.NewReader(body))
	req.ContentLength = -1
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()

	m.APIMoo(w, req)

	if w.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("status = %d, want %d", w.Code, http.StatusRequestEntityTooLarge)
	}
}

func TestAPIMoo_Multipart(t *testing.T) {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	_ = mw.WriteField("text", "hello multipart")
	_ = mw.Close()

	req := httptest.NewRequest("POST", "/api/moo", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	w := httptest.NewRecorder()

	m := &Module{columns: 40}
	m.APIMoo(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusOK)
	}
	var resp MooResponse
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if !strings.Contains(resp.Output, "hello multipart") {
		t.Errorf("output does not contain the submitted text: %s", resp.Output)
	}
}

func TestAPIMoo_RejectsMalformedFormBody(t *testing.T) {
	m := &Module{columns: 40}
	req := httptest.NewRequest("POST", "/api/moo", strings.NewReader("text=hello&junk=%zz"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()

	m.APIMoo(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusBadRequest)
	}
	var resp ErrorResponse
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if resp.Error != "bad request" {
		t.Errorf("error = %q, want bad request", resp.Error)
	}
}

func TestAPIMoo_ClampsColumns(t *testing.T) {
	m := &Module{columns: 40}
	req := httptest.NewRequest("POST", "/api/moo",
		strings.NewReader(`{"text":"the quick brown fox jumps over the lazy dog and keeps running","columns":-5}`))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	m.APIMoo(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusOK)
	}
	var resp MooResponse
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	for _, line := range strings.Split(resp.Output, "\n") {
		if len(line) > 44 {
			t.Errorf("unclamped line width %d: %q", len(line), line)
		}
	}
}

func TestAPIMoo_Concurrent(t *testing.T) {
	m := NewModule()

	// Test concurrent requests don't cause race conditions
	const numRequests = maxConcurrentMoo
	done := make(chan bool, numRequests)
	errors := make(chan error, numRequests)

	for i := 0; i < numRequests; i++ {
		go func(id int) {
			body := `{"text":"concurrent test","cow":"default","action":"say"}`
			req := httptest.NewRequest("POST", "/api/moo", strings.NewReader(body))
			req.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()

			m.APIMoo(w, req)

			if w.Code != http.StatusOK {
				errors <- fmt.Errorf("request %d: status = %d", id, w.Code)
			}

			done <- true
		}(i)
	}

	// Wait for all requests to complete
	for i := 0; i < numRequests; i++ {
		<-done
	}

	close(errors)
	for err := range errors {
		t.Error(err)
	}
}

func TestAPIMoo_LargePayload(t *testing.T) {
	m := NewModule()

	// Test with large text input
	largeText := strings.Repeat("This is a very long line of text. ", 1000)
	body := fmt.Sprintf(`{"text":"%s","cow":"default"}`, largeText)

	req := httptest.NewRequest("POST", "/api/moo", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	m.APIMoo(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Large payload: status = %d, want %d", w.Code, http.StatusOK)
	}
}

func TestAPIMoo_Unicode(t *testing.T) {
	m := NewModule()

	tests := []struct {
		name string
		text string
	}{
		{"chinese", "你好世界"},
		{"emoji", "Hello 🐄🐮"},
		{"arabic", "مرحبا بك"},
		{"hebrew", "שלום"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			body := fmt.Sprintf(`{"text":"%s","cow":"default"}`, tt.text)
			req := httptest.NewRequest("POST", "/api/moo", strings.NewReader(body))
			req.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()

			m.APIMoo(w, req)

			if w.Code != http.StatusOK {
				t.Errorf("Unicode test %s: status = %d", tt.name, w.Code)
			}
		})
	}
}

func fillMooSlots(t *testing.T) {
	t.Helper()
	for len(mooSlots) < cap(mooSlots) {
		mooSlots <- struct{}{}
	}
	t.Cleanup(func() {
		for len(mooSlots) > 0 {
			<-mooSlots
		}
	})
}

func TestAPIMoo_BusyReturns503(t *testing.T) {
	m := &Module{columns: 40}
	fillMooSlots(t)

	w := httptest.NewRecorder()
	m.APIMoo(w, httptest.NewRequest(http.MethodGet, "/api/moo?text=moo", nil))
	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", w.Code)
	}
	if got := w.Header().Get("Retry-After"); got != "1" {
		t.Errorf("Retry-After = %q, want 1", got)
	}
	var resp ErrorResponse
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil || resp.Error == "" {
		t.Errorf("want a JSON error body, got %v %q", err, resp.Error)
	}

	for name, h := range map[string]http.HandlerFunc{
		"/health":    CORS(Health("test", "disabled")),
		"/api/cows":  CORS(m.APICows),
		"/api/moods": CORS(m.APIMoods),
	} {
		w := httptest.NewRecorder()
		h(w, httptest.NewRequest(http.MethodGet, name, nil))
		if w.Code != http.StatusOK {
			t.Errorf("%s with moo full: status = %d, want 200", name, w.Code)
		}
	}

	<-mooSlots
	w = httptest.NewRecorder()
	m.APIMoo(w, httptest.NewRequest(http.MethodGet, "/api/moo?text=moo", nil))
	if w.Code != http.StatusOK {
		t.Errorf("one slot free: status = %d, want 200", w.Code)
	}
}

// TestAPIMoo_InvalidBeatsBusy: only balloonError rejects this body, so it
// fails if the acquire moves above the last validation.
func TestAPIMoo_InvalidBeatsBusy(t *testing.T) {
	fillMooSlots(t)

	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	_ = mw.WriteField("text", strings.Repeat("x", 500)+strings.Repeat("\n", 64000))
	_ = mw.WriteField("columns", "500")
	_ = mw.Close()
	req := httptest.NewRequest(http.MethodPost, "/api/moo", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	w := httptest.NewRecorder()
	(&Module{columns: 40}).APIMoo(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400", w.Code)
	}
}

type blockingWriter struct {
	*httptest.ResponseRecorder
	writing, proceed chan struct{}
}

func (b *blockingWriter) Write(p []byte) (int, error) {
	close(b.writing)
	<-b.proceed
	return b.ResponseRecorder.Write(p)
}

func TestAPIMoo_HoldsSlotThroughWrite(t *testing.T) {
	w := &blockingWriter{httptest.NewRecorder(), make(chan struct{}), make(chan struct{})}
	done := make(chan struct{})
	go func() {
		defer close(done)
		(&Module{columns: 40}).APIMoo(w, httptest.NewRequest(http.MethodGet, "/api/moo?text=moo", nil))
	}()

	<-w.writing
	if n := len(mooSlots); n != 1 {
		t.Errorf("%d slots held during the write, want 1", n)
	}
	close(w.proceed)
	<-done
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", w.Code)
	}
	if n := len(mooSlots); n != 0 {
		t.Errorf("%d slots held after the response, want 0", n)
	}
}

func TestPage_BusyRendersDefault(t *testing.T) {
	m := &Module{columns: 40}
	for len(pageSlots) < cap(pageSlots) {
		pageSlots <- struct{}{}
	}
	t.Cleanup(func() {
		for len(pageSlots) > 0 {
			<-pageSlots
		}
	})

	w := httptest.NewRecorder()
	m.Page()(w, httptest.NewRequest(http.MethodGet, "/?t=hi", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", w.Code)
	}
	body := w.Body.String()
	if strings.Contains(body, "&lt; hi &gt;") || !strings.Contains(body, "&lt; moo. &gt;") {
		t.Errorf("page full: want the default balloon, not the query text")
	}
	if !strings.Contains(body, "\nhi</textarea>") {
		t.Errorf("page full: the field lost the query text")
	}

	<-pageSlots
	bw := &blockingWriter{httptest.NewRecorder(), make(chan struct{}), make(chan struct{})}
	done := make(chan struct{})
	go func() {
		defer close(done)
		m.Page()(bw, httptest.NewRequest(http.MethodGet, "/?t=hi", nil))
	}()
	<-bw.writing
	if n := len(pageSlots); n != cap(pageSlots) {
		t.Errorf("%d slots held during the write, want %d", n, cap(pageSlots))
	}
	close(bw.proceed)
	<-done
	if !strings.Contains(bw.Body.String(), "&lt; hi &gt;") {
		t.Errorf("one slot free: want the query text rendered")
	}
	if n := len(pageSlots); n != cap(pageSlots)-1 {
		t.Errorf("%d slots held after the page returned, want %d", n, cap(pageSlots)-1)
	}
}
