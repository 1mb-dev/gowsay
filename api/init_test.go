package api

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"html"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/1mb-dev/gowsay/v3/cow"
	runewidth "github.com/mattn/go-runewidth"
)

const testSecret = "test-secret"

func newSignedModule() *Module {
	return &Module{signingSecret: testSecret, columns: 40}
}

// signSlack attaches the timestamp and signature headers Slack would send.
func signSlack(t *testing.T, req *http.Request, body []byte, ts time.Time) {
	t.Helper()
	stamp := strconv.FormatInt(ts.Unix(), 10)
	mac := hmac.New(sha256.New, []byte(testSecret))
	mac.Write([]byte(signatureVersion + ":" + stamp + ":"))
	mac.Write(body)
	req.Header.Set(slackTimestampHeader, stamp)
	req.Header.Set(slackSignatureHeader, signaturePrefix+hex.EncodeToString(mac.Sum(nil)))
}

func newSignedRequest(t *testing.T, target string, body []byte, ts time.Time) *http.Request {
	t.Helper()
	req := httptest.NewRequest("POST", target, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	signSlack(t, req, body, ts)
	return req
}

func decodeSlackResponse(t *testing.T, w *httptest.ResponseRecorder) SlackResponse {
	t.Helper()
	var resp SlackResponse
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatalf("decode Slack response: %v", err)
	}
	return resp
}

func TestModule_Gowsay(t *testing.T) {
	tests := []struct {
		name string
		text string
	}{
		{name: "default", text: "all you see"},
		{name: "help", text: commandHelp},
		{name: "surprise", text: commandSurprise},
		{name: "think-default", text: "think thinking"},
		{name: "think-apt", text: "think apt thinking"},
		{name: "think-apt-greedy", text: "think apt greedy thinking"},
		{name: "think-random", text: "think random greedy thinking"},
		{name: "think-random-random", text: "think random random thinking"},
		{name: "think-random-random-random", text: "think random random"},
		{name: "say-random-random", text: "random random all you see"},
		{name: "say-apt-young", text: "apt young all you see"},
		{name: "say-apt", text: "apt all you see"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			body := []byte(url.Values{"text": {tt.text}}.Encode())
			req := newSignedRequest(t, "/say", body, time.Now())
			w := httptest.NewRecorder()

			newSignedModule().Gowsay(w, req)

			if w.Code != http.StatusOK {
				t.Fatalf("status = %d, want %d", w.Code, http.StatusOK)
			}
			if resp := decodeSlackResponse(t, w); resp.Text == "" {
				t.Error("response text is empty")
			}
		})
	}
}

func TestModule_GowsayRejectsWithoutSecret(t *testing.T) {
	body := []byte("text=hello")
	req := newSignedRequest(t, "/say", body, time.Now())
	w := httptest.NewRecorder()

	(&Module{columns: 40}).Gowsay(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want %d", w.Code, http.StatusUnauthorized)
	}
}

func TestModule_GowsayRejectsBadSignature(t *testing.T) {
	body := []byte("text=hello")
	req := newSignedRequest(t, "/say", body, time.Now())
	req.Header.Set(slackSignatureHeader, signaturePrefix+strings.Repeat("0", 64))
	w := httptest.NewRecorder()

	newSignedModule().Gowsay(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want %d", w.Code, http.StatusUnauthorized)
	}
}

func TestModule_GowsayRejectsTamperedBody(t *testing.T) {
	body := []byte("text=evil")
	req := httptest.NewRequest("POST", "/say", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	// Sign different bytes than the body carries.
	signSlack(t, req, []byte("text=hello"), time.Now())
	w := httptest.NewRecorder()

	newSignedModule().Gowsay(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want %d", w.Code, http.StatusUnauthorized)
	}
}

func TestModule_GowsayRejectsStaleTimestamp(t *testing.T) {
	body := []byte("text=hello")
	req := newSignedRequest(t, "/say", body, time.Now().Add(-6*time.Minute))
	w := httptest.NewRecorder()

	newSignedModule().Gowsay(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want %d", w.Code, http.StatusUnauthorized)
	}
}

func TestModule_GowsayRejectsFutureTimestamp(t *testing.T) {
	body := []byte("text=hello")
	req := newSignedRequest(t, "/say", body, time.Now().Add(6*time.Minute))
	w := httptest.NewRecorder()

	newSignedModule().Gowsay(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want %d", w.Code, http.StatusUnauthorized)
	}
}

func TestModule_GowsayRejectsMissingSignature(t *testing.T) {
	req := httptest.NewRequest("POST", "/say", strings.NewReader("text=hello"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()

	newSignedModule().Gowsay(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want %d", w.Code, http.StatusUnauthorized)
	}
}

func TestModule_GowsayIgnoresQueryText(t *testing.T) {
	req := newSignedRequest(t, "/say?text=fromquery", nil, time.Now())
	w := httptest.NewRecorder()

	newSignedModule().Gowsay(w, req)

	if strings.Contains(w.Body.String(), "fromquery") {
		t.Errorf("query text leaked into the response: %s", w.Body.String())
	}
}

func TestModule_GowsayRejectsMalformedBody(t *testing.T) {
	body := []byte("text=%zz")
	req := newSignedRequest(t, "/say", body, time.Now())
	w := httptest.NewRecorder()

	newSignedModule().Gowsay(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want %d", w.Code, http.StatusBadRequest)
	}
}

func TestModule_GowsayRejectsOversizedBody(t *testing.T) {
	m := newSignedModule()
	body := "text=" + strings.Repeat("a", maxRequestBodyBytes)
	req := httptest.NewRequest("POST", "/say", strings.NewReader(body))
	req.ContentLength = -1
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()

	m.Gowsay(w, req)

	if w.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("status = %d, want %d", w.Code, http.StatusRequestEntityTooLarge)
	}
}

func TestModule_GowsayMultipart(t *testing.T) {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	_ = mw.WriteField("text", "hellomultipart")
	_ = mw.Close()

	req := httptest.NewRequest("POST", "/say", bytes.NewReader(buf.Bytes()))
	req.Header.Set("Content-Type", mw.FormDataContentType())
	signSlack(t, req, buf.Bytes(), time.Now())
	w := httptest.NewRecorder()

	newSignedModule().Gowsay(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", w.Code, http.StatusOK)
	}
	if !strings.Contains(w.Body.String(), "hellomultipart") {
		t.Errorf("response does not contain the submitted text: %s", w.Body.String())
	}
}

func TestModule_GowsayMethodNotAllowed(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /say", newSignedModule().Gowsay)
	w := httptest.NewRecorder()

	mux.ServeHTTP(w, httptest.NewRequest("GET", "/say", nil))

	if w.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusMethodNotAllowed)
	}
	if allow := w.Header().Get("Allow"); !strings.Contains(allow, "POST") {
		t.Errorf("Allow = %q, want POST", allow)
	}
}

func TestModule_GowsayFenceCannotBreakOut(t *testing.T) {
	body := []byte(url.Values{"text": {"```<!channel>```"}}.Encode())
	req := newSignedRequest(t, "/say", body, time.Now())
	w := httptest.NewRecorder()

	newSignedModule().Gowsay(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusOK)
	}
	resp := decodeSlackResponse(t, w)
	if got := strings.Count(resp.Text, "```"); got != 2 {
		t.Errorf("fence count = %d, want 2 (open and close only): %q", got, resp.Text)
	}
	if strings.Contains(resp.Text, "<!channel>") {
		t.Errorf("unescaped mention reached the payload: %q", resp.Text)
	}
	if !strings.Contains(resp.Text, "&lt;!channel&gt;") {
		t.Errorf("mention is not entity-encoded: %q", resp.Text)
	}
}

// TestModule_GowsayDropsControlCharacters: a workspace member's art reaches
// other members' clipboards, so /say normalises text as /api/moo does.
func TestModule_GowsayDropsControlCharacters(t *testing.T) {
	body := []byte("text=hi%1Bthere%08")
	req := newSignedRequest(t, "/say", body, time.Now())
	w := httptest.NewRecorder()

	newSignedModule().Gowsay(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusOK)
	}
	resp := decodeSlackResponse(t, w)
	if strings.ContainsAny(resp.Text, "\x1b\x08") {
		t.Errorf("response carries a control character: %q", resp.Text)
	}
	if !strings.Contains(resp.Text, "hithere") {
		t.Errorf("response lost the text around the controls: %q", resp.Text)
	}
}

func TestFormatSlackCode(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "plain text keeps its fence",
			input: "hello",
			want:  "```\nhello\n```",
		},
		{
			name:  "backtick runs become apostrophes",
			input: "a ```b``` c",
			want:  "```\na '''b''' c\n```",
		},
		{
			name:  "entities are encoded ampersand first",
			input: "R&D <tag>",
			want:  "```\nR&amp;D &lt;tag&gt;\n```",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := formatSlackCode(tt.input); got != tt.want {
				t.Errorf("formatSlackCode(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

// TestFormatSlackCodeKeepsBalloonWidth: the fence escape runs after the cow is
// drawn, so it must keep every balloon row as wide as the border.
func TestFormatSlackCodeKeepsBalloonWidth(t *testing.T) {
	for _, text := range []string{"```", "a```b", "``````", "x```"} {
		t.Run(text, func(t *testing.T) {
			got := formatSlackCode(cow.Render([]string{text}, "default", "", cow.ActionSay, 40))
			if n := strings.Count(got, "```"); n != 2 {
				t.Fatalf("output holds %d fences, want 2: %q", n, got)
			}
			art := html.UnescapeString(strings.TrimSuffix(strings.TrimPrefix(got, "```\n"), "\n```"))
			lines := strings.Split(art, "\n")
			border := runewidth.StringWidth(lines[0])
			for _, line := range lines[1:] {
				if strings.Trim(strings.TrimSpace(line), "-") == "" {
					break
				}
				if w := runewidth.StringWidth(line); w != border+1 {
					t.Errorf("balloon row %q is %d cells, want %d", line, w, border+1)
				}
			}
		})
	}
}

func TestModule_motd(t *testing.T) {
	m := &Module{columns: 40}
	w := httptest.NewRecorder()
	m.motd(w)

	if w.Body.Len() == 0 {
		t.Error("motd wrote no body")
	}
}

func TestReasonLimiter(t *testing.T) {
	var l reasonLimiter
	now := time.Now()

	if !l.allow(reasonBadSignature, now) {
		t.Fatal("first line should be allowed")
	}
	if l.allow(reasonBadSignature, now.Add(time.Second)) {
		t.Error("second line inside the interval should be suppressed")
	}
	if !l.allow(reasonNoSecret, now.Add(time.Second)) {
		t.Error("every reason gets its own first line")
	}
	if !l.allow(reasonBadSignature, now.Add(rejectLogInterval)) {
		t.Error("line after the interval should be allowed")
	}
}

func Test_writeJSON(t *testing.T) {
	w := httptest.NewRecorder()
	response := map[string]string{"test": "data"}

	writeJSON(w, response, http.StatusOK)

	// Verify content type header
	if got := w.Header().Get("Content-Type"); got != "application/json" {
		t.Errorf("Content-Type = %s, want application/json", got)
	}

	// Verify status code
	if w.Code != http.StatusOK {
		t.Errorf("Status = %d, want %d", w.Code, http.StatusOK)
	}

	// Verify valid JSON response
	var result map[string]string
	if err := json.NewDecoder(w.Body).Decode(&result); err != nil {
		t.Errorf("Response should be valid JSON: %v", err)
	}
}

func Test_sanitize(t *testing.T) {
	tests := []struct {
		name  string
		input []string
		want  []string
	}{
		{
			name:  "removes_whitespace_only_entries",
			input: []string{"abc", " ", " abc"},
			want:  []string{"abc", " abc"},
		},
		{
			name:  "preserves_all_non_whitespace",
			input: []string{"hello", "world"},
			want:  []string{"hello", "world"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := sanitize(tt.input)
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("sanitize() = %v, want %v", got, tt.want)
			}
		})
	}
}

func Test_NewModule(t *testing.T) {
	tests := []struct {
		name        string
		secretEnv   string
		columnsEnv  string
		wantSecret  string
		wantColumns int
	}{
		{
			name:        "no secret is unconfigured",
			secretEnv:   "",
			columnsEnv:  "",
			wantSecret:  "",
			wantColumns: 40,
		},
		{
			name:        "custom values",
			secretEnv:   "s3cret",
			columnsEnv:  "80",
			wantSecret:  "s3cret",
			wantColumns: 80,
		},
		{
			name:        "invalid columns",
			secretEnv:   "s3cret",
			columnsEnv:  "invalid",
			wantSecret:  "s3cret",
			wantColumns: 40,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv(envSigningSecret, tt.secretEnv)
			t.Setenv("GOWSAY_COLUMNS", tt.columnsEnv)

			got := NewModule()
			if got.signingSecret != tt.wantSecret {
				t.Errorf("NewModule().signingSecret = %q, want %q", got.signingSecret, tt.wantSecret)
			}
			if got.columns != tt.wantColumns {
				t.Errorf("NewModule().columns = %d, want %d", got.columns, tt.wantColumns)
			}
		})
	}
}

func TestModule_SayStatus(t *testing.T) {
	if got := (&Module{}).SayStatus(); got != "disabled" {
		t.Errorf("SayStatus() = %q, want disabled", got)
	}
	if got := (&Module{signingSecret: "x"}).SayStatus(); got != "enabled" {
		t.Errorf("SayStatus() = %q, want enabled", got)
	}
}

func TestModule_GowsayJoinsWords(t *testing.T) {
	tests := []struct {
		name string
		text string
	}{
		{"plain", "hello integration"},
		{"think", "think apt hello integration"},
		{"surprise", "surprise hello integration"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			body := []byte(url.Values{"text": {tt.text}}.Encode())
			req := newSignedRequest(t, "/say", body, time.Now())
			w := httptest.NewRecorder()

			newSignedModule().Gowsay(w, req)

			if w.Code != http.StatusOK {
				t.Fatalf("status = %d, want %d", w.Code, http.StatusOK)
			}
			resp := decodeSlackResponse(t, w)
			for line := range strings.SplitSeq(resp.Text, "\n") {
				if strings.Contains(line, "hello") && strings.Contains(line, "integration") {
					return
				}
			}
			t.Errorf("message should render on one balloon line, got:\n%s", resp.Text)
		})
	}
}
