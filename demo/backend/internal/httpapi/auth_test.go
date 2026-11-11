package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"kvserver-demo/internal/api"
	"kvserver-demo/internal/auth"
)

func request(s http.Handler, method, path, body string, cookie *http.Cookie, origin string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, "http://demo.test"+path, strings.NewReader(body))
	if cookie != nil {
		r.AddCookie(cookie)
	}
	if origin != "" {
		r.Header.Set("Origin", origin)
	}
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	return w
}
func expectCode(t *testing.T, w *httptest.ResponseRecorder, status int, code api.ErrorCode) {
	t.Helper()
	var e api.Error
	_ = json.Unmarshal(w.Body.Bytes(), &e)
	if w.Code != status || e.Code != code {
		t.Fatalf("status=%d body=%s want %d %s", w.Code, w.Body, status, code)
	}
}
func TestAuthRoutes(t *testing.T) {
	now := time.Now()
	s := NewHandler(Options{Auth: auth.Config{Password: "secret", PublicOrigin: "http://demo.test", InsecureHTTP: true, Now: func() time.Time { return now }}})
	expectCode(t, request(s, "POST", "/api/auth/login", `{"password":"wrong"}`, nil, "http://demo.test"), 401, api.Unauthorized)
	expectCode(t, request(s, "POST", "/api/auth/login", `{"password":"secret"}`, nil, "http://evil.test"), 401, api.Unauthorized)
	w := request(s, "POST", "/api/auth/login", `{"password":"secret"}`, nil, "http://demo.test")
	if w.Code != 200 {
		t.Fatal(w.Body)
	}
	cookie := w.Result().Cookies()[0]
	var session api.SessionResponse
	json.Unmarshal(w.Body.Bytes(), &session)
	if !session.Authenticated {
		t.Fatal(session)
	}
	for _, path := range []string{"/api/kv", "/api/nodes/0/stop", "/api/network", "/api/cluster/reset", "/api/scenarios", "/api/scenarios/current"} {
		method := "POST"
		if path == "/api/kv" || path == "/api/network" {
			method = "PUT"
		}
		if path == "/api/scenarios/current" {
			method = "DELETE"
		}
		expectCode(t, request(s, method, path, "", nil, "http://demo.test"), 401, api.Unauthorized)
		expectCode(t, request(s, method, path, "", cookie, "http://evil.test"), 401, api.Unauthorized)
	}
	expectCode(t, request(s, "GET", "/api/kv?key=a", "", nil, ""), 401, api.Unauthorized)
	if request(s, "POST", "/api/auth/logout", "", cookie, "http://demo.test").Code != 200 {
		t.Fatal("logout")
	}
	expectCode(t, request(s, "GET", "/api/kv?key=a", "", cookie, ""), 401, api.Unauthorized)
	w = request(s, "POST", "/api/auth/login", `{"password":"secret"}`, nil, "http://demo.test")
	cookie = w.Result().Cookies()[0]
	now = now.Add(8 * time.Hour)
	expectCode(t, request(s, "GET", "/api/kv?key=a", "", cookie, ""), 401, api.Unauthorized)
}
func TestUnavailableAuth(t *testing.T) {
	s := NewHandler()
	w := request(s, "GET", "/api/auth/session", "", nil, "")
	var session api.SessionResponse
	json.Unmarshal(w.Body.Bytes(), &session)
	if w.Code != 200 || session.AdminConfigured {
		t.Fatal(w.Body)
	}
	expectCode(t, request(s, "POST", "/api/auth/login", `{"password":"x"}`, nil, "http://demo.test"), 503, api.AdminUnavailable)
	expectCode(t, request(s, "PUT", "/api/kv", "", nil, "http://demo.test"), 503, api.AdminUnavailable)
}
