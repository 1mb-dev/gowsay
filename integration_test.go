package main

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/1mb-dev/gowsay/v3/api"
)

const integrationSecret = "integration-secret"

func signIntegrationRequest(t *testing.T, req *http.Request, body []byte) {
	t.Helper()
	stamp := strconv.FormatInt(time.Now().Unix(), 10)
	mac := hmac.New(sha256.New, []byte(integrationSecret))
	mac.Write([]byte("v0:" + stamp + ":"))
	mac.Write(body)
	req.Header.Set("X-Slack-Request-Timestamp", stamp)
	req.Header.Set("X-Slack-Signature", "v0="+hex.EncodeToString(mac.Sum(nil)))
}

// TestServerIntegration tests the full HTTP server with all endpoints
func TestServerIntegration(t *testing.T) {
	// NewModule reads the secret at construction; set it first. The page tests
	// own the page's env; a stray value here must not move an assertion.
	t.Setenv("SLACK_SIGNING_SECRET", integrationSecret)
	t.Setenv("GOWSAY_COLUMNS", "")
	t.Setenv("GOWSAY_PUBLIC_URL", "")

	module := api.NewModule()

	// Production route table, not a copy.
	server := httptest.NewServer(routes(module))
	defer server.Close()

	client := server.Client()
	baseURL := server.URL

	t.Run("HealthCheck", func(t *testing.T) {
		resp, err := client.Get(baseURL + "/health")
		if err != nil {
			t.Fatalf("Failed to call /health: %v", err)
		}
		defer func() { _ = resp.Body.Close() }()

		if resp.StatusCode != http.StatusOK {
			t.Errorf("Expected status 200, got %d", resp.StatusCode)
		}

		var health api.HealthResponse
		if err := json.NewDecoder(resp.Body).Decode(&health); err != nil {
			t.Fatalf("Failed to decode health: %v", err)
		}
		if health.Version == "" {
			t.Error("Health response should contain version info")
		}
		if health.Say != "enabled" {
			t.Errorf("Health say = %q, want enabled", health.Say)
		}
	})

	t.Run("CompleteAPIFlow", func(t *testing.T) {
		// Step 1: Get available cows
		resp, err := client.Get(baseURL + "/api/cows")
		if err != nil {
			t.Fatalf("Failed to get cows: %v", err)
		}
		if resp.StatusCode != http.StatusOK {
			t.Errorf("GET /api/cows: expected 200, got %d", resp.StatusCode)
		}

		var cowsResult map[string][]string
		if err := json.NewDecoder(resp.Body).Decode(&cowsResult); err != nil {
			t.Fatalf("Failed to decode cows: %v", err)
		}
		_ = resp.Body.Close()

		cows, ok := cowsResult["cows"]
		if !ok || len(cows) == 0 {
			t.Fatal("Expected non-empty cows list")
		}

		// Step 2: Get available moods
		resp, err = client.Get(baseURL + "/api/moods")
		if err != nil {
			t.Fatalf("Failed to get moods: %v", err)
		}
		if resp.StatusCode != http.StatusOK {
			t.Errorf("GET /api/moods: expected 200, got %d", resp.StatusCode)
		}

		var moodsResult map[string][]string
		if err := json.NewDecoder(resp.Body).Decode(&moodsResult); err != nil {
			t.Fatalf("Failed to decode moods: %v", err)
		}
		_ = resp.Body.Close()

		moods, ok := moodsResult["moods"]
		if !ok || len(moods) == 0 {
			t.Fatal("Expected non-empty moods list")
		}

		// Step 3: Test valid JSON POST request
		reqBody := map[string]string{
			"text":   "Hello Integration Test",
			"cow":    "default",
			"action": "say",
		}
		jsonData, _ := json.Marshal(reqBody)

		resp, err = client.Post(
			baseURL+"/api/moo",
			"application/json",
			bytes.NewBuffer(jsonData),
		)
		if err != nil {
			t.Fatalf("POST /api/moo (JSON): %v", err)
		}
		if resp.StatusCode != http.StatusOK {
			body, _ := io.ReadAll(resp.Body)
			t.Errorf("POST /api/moo (JSON): expected 200, got %d. Body: %s", resp.StatusCode, body)
		}

		var mooResp api.MooResponse
		if err := json.NewDecoder(resp.Body).Decode(&mooResp); err != nil {
			t.Fatalf("Failed to decode moo response: %v", err)
		}
		_ = resp.Body.Close()

		if mooResp.Output == "" || !strings.Contains(mooResp.Output, "Hello Integration Test") {
			t.Error("Moo output should contain input text")
		}

		// Step 4: Test valid GET request with query params
		resp, err = client.Get(baseURL + "/api/moo?text=Query+Test&cow=dragon&action=think")
		if err != nil {
			t.Fatalf("GET /api/moo (query): %v", err)
		}
		if resp.StatusCode != http.StatusOK {
			t.Errorf("GET /api/moo (query): expected 200, got %d", resp.StatusCode)
		}

		if err := json.NewDecoder(resp.Body).Decode(&mooResp); err != nil {
			t.Fatalf("Failed to decode query response: %v", err)
		}
		_ = resp.Body.Close()

		if !strings.Contains(mooResp.Output, "Query Test") {
			t.Error("Query response should contain input text")
		}

		// Step 5: Test random cow selection
		reqBody = map[string]string{
			"text": "Random test",
			"cow":  "random",
		}
		jsonData, _ = json.Marshal(reqBody)

		resp, err = client.Post(
			baseURL+"/api/moo",
			"application/json",
			bytes.NewBuffer(jsonData),
		)
		if err != nil {
			t.Fatalf("POST /api/moo (random): %v", err)
		}
		if resp.StatusCode != http.StatusOK {
			t.Errorf("POST /api/moo (random): expected 200, got %d", resp.StatusCode)
		}
		_ = resp.Body.Close()

		// Step 6: Test error handling - invalid cow
		reqBody = map[string]string{
			"text": "Test",
			"cow":  "nonexistent",
		}
		jsonData, _ = json.Marshal(reqBody)

		resp, err = client.Post(
			baseURL+"/api/moo",
			"application/json",
			bytes.NewBuffer(jsonData),
		)
		if err != nil {
			t.Fatalf("POST /api/moo (invalid cow): %v", err)
		}
		if resp.StatusCode != http.StatusBadRequest {
			t.Errorf("POST /api/moo (invalid cow): expected 400, got %d", resp.StatusCode)
		}
		_ = resp.Body.Close()

		// Step 7: Test error handling - missing text
		reqBody = map[string]string{
			"cow": "default",
		}
		jsonData, _ = json.Marshal(reqBody)

		resp, err = client.Post(
			baseURL+"/api/moo",
			"application/json",
			bytes.NewBuffer(jsonData),
		)
		if err != nil {
			t.Fatalf("POST /api/moo (missing text): %v", err)
		}
		if resp.StatusCode != http.StatusBadRequest {
			t.Errorf("POST /api/moo (missing text): expected 400, got %d", resp.StatusCode)
		}
		_ = resp.Body.Close()
	})

	t.Run("SlackSay", func(t *testing.T) {
		body := []byte("text=hello integration")

		req, _ := http.NewRequest("POST", baseURL+"/say", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		signIntegrationRequest(t, req, body)
		resp, err := client.Do(req)
		if err != nil {
			t.Fatalf("POST /say: %v", err)
		}
		out, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("signed POST /say: expected 200, got %d. Body: %s", resp.StatusCode, out)
		}
		if acao := resp.Header.Get("Access-Control-Allow-Origin"); acao != "" {
			t.Errorf("POST /say sets Access-Control-Allow-Origin = %q, want none", acao)
		}
		if !strings.Contains(string(out), "hello") || !strings.Contains(string(out), "integration") {
			t.Errorf("signed POST /say response does not contain the submitted text: %s", out)
		}

		unsigned, _ := http.NewRequest("POST", baseURL+"/say", bytes.NewReader(body))
		unsigned.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		resp, err = client.Do(unsigned)
		if err != nil {
			t.Fatalf("unsigned POST /say: %v", err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("unsigned POST /say: expected 401, got %d", resp.StatusCode)
		}

		resp, err = client.Get(baseURL + "/say")
		if err != nil {
			t.Fatalf("GET /say: %v", err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusMethodNotAllowed {
			t.Errorf("GET /say: expected 405, got %d", resp.StatusCode)
		}
		if allow := resp.Header.Get("Allow"); !strings.Contains(allow, "POST") {
			t.Errorf("GET /say Allow = %q, want POST", allow)
		}
	})

	t.Run("CORS_Preflight", func(t *testing.T) {
		req, _ := http.NewRequest("OPTIONS", baseURL+"/api/moo", nil)
		req.Header.Set("Origin", "http://example.com")
		req.Header.Set("Access-Control-Request-Method", "POST")

		resp, err := client.Do(req)
		if err != nil {
			t.Fatalf("Failed to send OPTIONS request: %v", err)
		}
		defer func() { _ = resp.Body.Close() }()

		if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusNoContent {
			t.Errorf("Expected status 200 or 204 for OPTIONS, got %d", resp.StatusCode)
		}

		if resp.Header.Get("Access-Control-Allow-Origin") == "" {
			t.Error("Expected CORS headers in preflight response")
		}
	})
}

// TestServerCapsHeaders: the request line counts against the header cap, so an
// oversized query never reaches a handler; the longest page link still does.
func TestServerCapsHeaders(t *testing.T) {
	t.Setenv("GOWSAY_COLUMNS", "")
	t.Setenv("GOWSAY_PUBLIC_URL", "")
	srv := httptest.NewUnstartedServer(nil)
	srv.Config = newServer("", routes(api.NewModule()))
	srv.Start()
	t.Cleanup(srv.Close)

	for _, tt := range []struct {
		name, path string
		want       int
	}{
		{"page link at the cap", "/?t=" + url.QueryEscape(strings.Repeat("\u00e9", 4096)), http.StatusOK},
		{"oversized query", "/api/moo?text=a&cow=" + strings.Repeat("x", 128<<10), http.StatusRequestHeaderFieldsTooLarge},
	} {
		t.Run(tt.name, func(t *testing.T) {
			resp, err := srv.Client().Get(srv.URL + tt.path)
			if err != nil {
				t.Fatal(err)
			}
			_ = resp.Body.Close()
			if resp.StatusCode != tt.want {
				t.Errorf("status = %d, want %d", resp.StatusCode, tt.want)
			}
		})
	}
}
