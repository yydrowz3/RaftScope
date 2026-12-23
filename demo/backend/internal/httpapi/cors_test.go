package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"kvserver-demo/internal/api"
	"kvserver-demo/internal/auth"
)

func TestCORS(t *testing.T) {
	const origin = "https://frontend.test"
	s := NewHandler(Options{Auth: auth.Config{Password: "secret", PublicOrigin: origin}})
	defer s.Close()
	for _, tc := range []struct {
		origin, method, headers string
		status                  int
	}{
		{origin, "POST", "Content-Type", 204},
		{origin, "GET", "Last-Event-ID", 204},
		{origin, "PUT", "content-type, LAST-EVENT-ID", 204},
		{origin, "DELETE", "", 204},
		{origin, "HEAD", "", 204},
		{"https://evil.test", "POST", "Content-Type", 403},
		{"null", "POST", "Content-Type", 403},
		{"", "POST", "Content-Type", 403},
		{origin, "PATCH", "Content-Type", 403},
		{origin, "POST", "Authorization", 403},
	} {
		r := httptest.NewRequest("OPTIONS", "https://api.test/api/auth/login", nil)
		r.Header.Set("Origin", tc.origin)
		r.Header.Set("Access-Control-Request-Method", tc.method)
		r.Header.Set("Access-Control-Request-Headers", tc.headers)
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		if w.Code != tc.status || len(w.Result().Cookies()) != 0 {
			t.Fatalf("%+v: status=%d", tc, w.Code)
		}
		if tc.status == 204 && (w.Header().Get("Access-Control-Allow-Origin") != origin || w.Header().Get("Access-Control-Allow-Credentials") != "true" || w.Header().Get("Access-Control-Allow-Headers") != "Content-Type, Last-Event-ID") {
			t.Fatal(w.Header())
		}
		if tc.origin != origin && w.Header().Get("Access-Control-Allow-Origin") != "" {
			t.Fatal(w.Header())
		}
	}
	for _, path := range []string{"/healthz", "/api/auth/session", "/api/kv", "/api/missing"} {
		w := request(s, "GET", path, "", nil, origin)
		if w.Header().Get("Access-Control-Allow-Origin") != origin || w.Header().Get("Access-Control-Allow-Credentials") != "true" || !strings.Contains(strings.Join(w.Header().Values("Vary"), ","), "Origin") {
			t.Fatal(path, w.Header())
		}
	}
	for _, badOrigin := range []string{"", "null", "https://evil.test", origin + "/"} {
		health := request(s, "GET", "/healthz", "", nil, badOrigin)
		if health.Code != http.StatusOK || health.Header().Get("Access-Control-Allow-Origin") != "" {
			t.Fatal(health.Code, health.Header())
		}
		w := request(s, "POST", "/api/auth/login", `{"password":"secret"}`, nil, badOrigin)
		if w.Code != http.StatusUnauthorized || w.Header().Get("Access-Control-Allow-Origin") != "" {
			t.Fatal(w.Code, w.Header())
		}
	}
	if sessions, ips := s.auth.Counts(); sessions != 0 || ips != 0 {
		t.Fatal("preflight or rejected origin reached authentication")
	}
	w := request(s, "POST", "/api/auth/login", `{"password":"secret"}`, nil, origin)
	if w.Code != 200 || w.Header().Get("Access-Control-Allow-Origin") != origin || len(w.Result().Cookies()) != 1 {
		t.Fatal("configured frontend could not sign in", w.Code, w.Header())
	}
	w = request(s, "POST", "/api/auth/logout", "", w.Result().Cookies()[0], origin)
	if w.Code != 200 || w.Header().Get("Access-Control-Allow-Credentials") != "true" || w.Result().Cookies()[0].MaxAge != -1 {
		t.Fatal("configured frontend could not sign out", w.Code, w.Header())
	}
}

func TestCORSAllowsAllOriginsWhenUnconfigured(t *testing.T) {
	for _, origin := range []string{"https://first.test", "http://localhost:5174", "null", ""} {
		t.Run(origin, func(t *testing.T) {
			s := NewHandler(Options{Auth: auth.Config{Password: "secret", InsecureHTTP: true}})
			defer s.Close()
			checkHeaders := func(w *httptest.ResponseRecorder) {
				t.Helper()
				if w.Header().Get("Access-Control-Allow-Origin") != origin || !strings.Contains(strings.Join(w.Header().Values("Vary"), ","), "Origin") {
					t.Fatal(w.Header())
				}
				wantCredentials := "true"
				if origin == "" {
					wantCredentials = ""
				}
				if w.Header().Get("Access-Control-Allow-Credentials") != wantCredentials {
					t.Fatal(w.Header())
				}
			}
			for _, tc := range []struct {
				path   string
				status int
			}{
				{"/healthz", 200}, {"/api/auth/session", 200}, {"/api/kv", 401}, {"/api/missing", 404},
			} {
				w := request(s, "GET", tc.path, "", nil, origin)
				if w.Code != tc.status {
					t.Fatal(tc.path, w.Code)
				}
				checkHeaders(w)
			}
			for _, tc := range []struct {
				method, headers string
				status          int
			}{
				{"POST", "Content-Type", 204}, {"GET", "Last-Event-ID", 204},
				{"PATCH", "Content-Type", 403}, {"POST", "Authorization", 403},
			} {
				r := httptest.NewRequest("OPTIONS", "http://demo.test/api/auth/login", nil)
				r.Header.Set("Origin", origin)
				r.Header.Set("Access-Control-Request-Method", tc.method)
				r.Header.Set("Access-Control-Request-Headers", tc.headers)
				w := httptest.NewRecorder()
				s.ServeHTTP(w, r)
				want := tc.status
				// A CORS preflight requires Origin.
				if origin == "" {
					want = 403
				}
				if w.Code != want {
					t.Fatal(tc, w.Code)
				}
				checkHeaders(w)
			}
			for _, tc := range []struct{ method, path string }{
				{"POST", "/api/cluster/reset"}, {"PUT", "/api/network"}, {"DELETE", "/api/scenarios/current"},
			} {
				w := request(s, tc.method, tc.path, "", nil, origin)
				expectCode(t, w, 401, api.Unauthorized)
				checkHeaders(w)
			}
			w := request(s, "POST", "/api/auth/login", `{"password":"wrong"}`, nil, origin)
			expectCode(t, w, 401, api.Unauthorized)
			checkHeaders(w)
			w = request(s, "POST", "/api/auth/login", `{"password":"secret"}`, nil, origin)
			if w.Code != 200 || len(w.Result().Cookies()) != 1 {
				t.Fatal(w.Code, w.Header())
			}
			checkHeaders(w)
			cookie := w.Result().Cookies()[0]
			// The session can mutate from a different origin or without Origin.
			if w := request(s, "POST", "/api/nodes/0/stop", "", cookie, "https://second.test"); w.Code != 404 {
				t.Fatal("authenticated request did not reach the API-only handler", w.Code)
			}
			w = request(s, "POST", "/api/auth/logout", "", cookie, "")
			if w.Code != 200 || w.Result().Cookies()[0].MaxAge != -1 {
				t.Fatal(w.Code, w.Header())
			}
			expectCode(t, request(s, "GET", "/api/kv", "", cookie, origin), 401, api.Unauthorized)
		})
	}
}
