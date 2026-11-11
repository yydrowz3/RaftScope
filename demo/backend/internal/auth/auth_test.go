package auth

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"sync"
	"testing"
	"time"

	"kvserver-demo/internal/api"
)

func TestSessions(t *testing.T) {
	now := time.Date(2026, 11, 4, 0, 0, 0, 0, time.UTC)
	m := New(Config{Password: "secret", PublicOrigin: "https://demo.test", Now: func() time.Time { return now }})
	r := httptest.NewRequest("POST", "https://demo.test/api/auth/login", nil)
	r.Header.Set("Origin", "https://demo.test")
	if !m.SameOrigin(r) {
		t.Fatal("same origin rejected")
	}
	for _, origin := range []string{"", "null", "https://evil.test", "https://demo.test/", "https://demo.test@evil.test"} {
		r.Header.Set("Origin", origin)
		if m.SameOrigin(r) {
			t.Fatal(origin)
		}
	}
	w := httptest.NewRecorder()
	if got := m.Login(w, r, "wrong"); got != api.Unauthorized {
		t.Fatal(got)
	}
	if got := m.Login(w, r, "secret"); got != "" {
		t.Fatal(got)
	}
	cookie := w.Result().Cookies()[0]
	if !cookie.Secure || !cookie.HttpOnly || cookie.SameSite != http.SameSiteStrictMode || cookie.MaxAge != 28800 {
		t.Fatal(cookie)
	}
	r.AddCookie(cookie)
	if !m.Session(r).Authenticated || New(Config{Password: "secret"}).Session(r).Authenticated {
		t.Fatal("session lifetime across managers")
	}
	now = now.Add(Lifetime - time.Nanosecond)
	if !m.Session(r).Authenticated {
		t.Fatal("early expiration")
	}
	now = now.Add(time.Nanosecond)
	if m.Session(r).Authenticated {
		t.Fatal("absolute expiry")
	}
	w = httptest.NewRecorder()
	if m.Login(w, r, "secret") != "" {
		t.Fatal("login")
	}
	r.Header.Del("Cookie")
	r.AddCookie(w.Result().Cookies()[0])
	m.Logout(httptest.NewRecorder(), r)
	if m.Session(r).Authenticated {
		t.Fatal("logout")
	}
}

func TestOriginPolicy(t *testing.T) {
	for _, configured := range []string{"", "https://frontend.test"} {
		m := New(Config{PublicOrigin: configured})
		for _, origin := range []string{"", "null", "http://localhost:5173", "https://frontend.test", "https://other.test", "https://frontend.test/"} {
			r := httptest.NewRequest("POST", "https://api.test/api/auth/login", nil)
			r.Header.Set("Origin", origin)
			want := configured == "" || origin == configured
			if got := m.SameOrigin(r); got != want {
				t.Fatalf("PUBLIC_ORIGIN=%q Origin=%q: allowed=%v, want %v", configured, origin, got, want)
			}
		}
	}
}

func TestLoginLogoutCookieAttributes(t *testing.T) {
	for _, sameSite := range []http.SameSite{0, http.SameSiteStrictMode, http.SameSiteNoneMode} {
		m := New(Config{Password: "secret", SameSite: sameSite, PublicOrigin: "https://frontend.test"})
		r := httptest.NewRequest("POST", "https://api.test/api/auth/login", nil)
		w := httptest.NewRecorder()
		if code := m.Login(w, r, "secret"); code != "" {
			t.Fatal(code)
		}
		login := w.Result().Cookies()[0]
		want := sameSite
		if want == 0 {
			want = http.SameSiteStrictMode
		}
		if login.SameSite != want || !login.Secure || !login.HttpOnly || login.Domain != "" || login.MaxAge != 28800 {
			t.Fatal(login)
		}
		r.AddCookie(login)
		w = httptest.NewRecorder()
		m.Logout(w, r)
		logout := w.Result().Cookies()[0]
		if logout.Name != login.Name || logout.Path != login.Path || logout.Domain != login.Domain || logout.SameSite != login.SameSite || logout.Secure != login.Secure || logout.HttpOnly != login.HttpOnly || logout.MaxAge != -1 || logout.Value != "" {
			t.Fatal("logout cookie attributes differ", logout)
		}
		if m.Session(r).Authenticated {
			t.Fatal("session survived logout")
		}
	}
}
func TestLimitsAndProxy(t *testing.T) {
	now := time.Now()
	m := New(Config{Password: "secret", InsecureHTTP: true, Now: func() time.Time { return now }})
	r := httptest.NewRequest("POST", "http://demo.test", nil)
	for i := 0; i < 5; i++ {
		if m.Login(httptest.NewRecorder(), r, "wrong") != api.Unauthorized {
			t.Fatal(i)
		}
	}
	if m.Login(httptest.NewRecorder(), r, "secret") != api.RateLimited {
		t.Fatal("limit")
	}
	now = now.Add(time.Minute)
	w := httptest.NewRecorder()
	if m.Login(w, r, "secret") != "" || w.Result().Cookies()[0].Secure {
		t.Fatal("expiry/local cookie")
	}
	for i := 0; i < MaxIPs+5; i++ {
		r.RemoteAddr = fmt.Sprintf("10.0.%d.%d:80", i/256, i%256)
		m.Login(httptest.NewRecorder(), r, "wrong")
	}
	_, ips := m.Counts()
	if ips != MaxIPs {
		t.Fatal(ips)
	}
	m = New(Config{Password: "secret", TrustedProxies: []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8")}})
	r.RemoteAddr = "10.0.0.1:80"
	r.Header.Set("X-Forwarded-For", "1.2.3.4, 10.0.0.2")
	if m.ip(r) != "1.2.3.4" {
		t.Fatal(m.ip(r))
	}
	r.RemoteAddr = "2.2.2.2:80"
	if m.ip(r) != "2.2.2.2" {
		t.Fatal("spoofed proxy")
	}
	for i := 0; i < MaxSessions; i++ {
		m.sessions[[32]byte{byte(i)}] = time.Now().Add(time.Hour)
	}
	if m.Login(httptest.NewRecorder(), r, "secret") != api.CapacityExceeded {
		t.Fatal("session bound")
	}
}
func TestConcurrentSessions(t *testing.T) {
	m := New(Config{Password: "secret"})
	var wg sync.WaitGroup
	for i := 0; i < 30; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			r := httptest.NewRequest("POST", "https://demo.test", nil)
			r.RemoteAddr = fmt.Sprintf("10.0.0.%d:80", i)
			w := httptest.NewRecorder()
			m.Login(w, r, "secret")
			for _, c := range w.Result().Cookies() {
				r.AddCookie(c)
			}
			m.Session(r)
			m.Logout(httptest.NewRecorder(), r)
		}(i)
	}
	wg.Wait()
	if sessions, _ := m.Counts(); sessions != 0 {
		t.Fatal(sessions)
	}
}
