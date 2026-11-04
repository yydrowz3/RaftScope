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
	m := New(Config{Password: "secret", Now: func() time.Time { return now }})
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
