// Package auth owns bounded, process-local administrator sessions.
package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"sync"
	"time"

	"kvserver-demo/internal/api"
)

const CookieName = "demo_session"
const Lifetime = 8 * time.Hour
const MaxSessions = 256
const MaxIPs = 1024

type Config struct {
	Password       string
	InsecureHTTP   bool          // Explicit local development only; secure is the default.
	PublicOrigin   string        // Optional exact frontend origin; empty allows all origins.
	SameSite       http.SameSite // Zero defaults to Strict; None requires secure HTTPS configuration.
	TrustedProxies []netip.Prefix
	Now            func() time.Time
}
type bucket struct {
	until time.Time
	count int
}
type Manager struct {
	mu         sync.Mutex
	digest     [32]byte
	configured bool
	cfg        Config
	sessions   map[[32]byte]time.Time
	attempts   map[string]bucket
}

func New(cfg Config) *Manager {
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	m := &Manager{digest: sha256.Sum256([]byte(cfg.Password)), configured: cfg.Password != "", cfg: cfg, sessions: make(map[[32]byte]time.Time), attempts: make(map[string]bucket)}
	m.cfg.Password = ""
	return m
}
func (m *Manager) prune(now time.Time) {
	for token, expiry := range m.sessions {
		if !now.Before(expiry) {
			delete(m.sessions, token)
		}
	}
	for ip, b := range m.attempts {
		if !now.Before(b.until) {
			delete(m.attempts, ip)
		}
	}
}
func (m *Manager) Session(r *http.Request) api.SessionResponse {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := m.cfg.Now()
	m.prune(now)
	result := api.SessionResponse{AdminConfigured: m.configured}
	if c, err := r.Cookie(CookieName); err == nil {
		if expiry, ok := m.sessions[sha256.Sum256([]byte(c.Value))]; ok {
			result.Authenticated = true
			result.ExpiresAt = &expiry
		}
	}
	return result
}
func (m *Manager) trusted(ip netip.Addr) bool {
	for _, prefix := range m.cfg.TrustedProxies {
		if prefix.Contains(ip) {
			return true
		}
	}
	return false
}
func (m *Manager) ip(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	addr, err := netip.ParseAddr(host)
	if err != nil {
		return "unknown"
	}
	addr = addr.Unmap()
	// Walk from the socket peer through trusted hops; an untrusted hop terminates parsing.
	if m.trusted(addr) {
		parts := strings.Split(r.Header.Get("X-Forwarded-For"), ",")
		for i := len(parts) - 1; i >= 0 && m.trusted(addr); i-- {
			next, err := netip.ParseAddr(strings.TrimSpace(parts[i]))
			if err != nil {
				break
			}
			addr = next.Unmap()
		}
	}
	return addr.String()
}
func (m *Manager) SameOrigin(r *http.Request) bool {
	expected := m.cfg.PublicOrigin
	if expected == "" {
		return true
	}
	origin := r.Header.Get("Origin")
	u, err := url.Parse(origin)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != "" && u.User == nil && u.Path == "" && u.RawQuery == "" && u.Fragment == "" && origin == expected
}
func (m *Manager) Login(w http.ResponseWriter, r *http.Request, password string) api.ErrorCode {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := m.cfg.Now()
	m.prune(now)
	if !m.configured {
		return api.AdminUnavailable
	}
	ip := m.ip(r)
	b, ok := m.attempts[ip]
	if !ok {
		if len(m.attempts) >= MaxIPs {
			return api.RateLimited
		}
		b = bucket{until: now.Add(time.Minute)}
	}
	if b.count >= 5 {
		return api.RateLimited
	}
	b.count++
	m.attempts[ip] = b
	digest := sha256.Sum256([]byte(password))
	if subtle.ConstantTimeCompare(digest[:], m.digest[:]) != 1 {
		return api.Unauthorized
	}
	if len(m.sessions) >= MaxSessions {
		return api.CapacityExceeded
	}
	token := rand.Text()
	expiry := now.Add(Lifetime)
	m.sessions[sha256.Sum256([]byte(token))] = expiry
	cookie := m.sessionCookie(token, int(Lifetime.Seconds()))
	cookie.Expires = expiry
	http.SetCookie(w, cookie)
	return ""
}
func (m *Manager) Logout(w http.ResponseWriter, r *http.Request) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if c, err := r.Cookie(CookieName); err == nil {
		delete(m.sessions, sha256.Sum256([]byte(c.Value)))
	}
	http.SetCookie(w, m.sessionCookie("", -1))
}

func (m *Manager) sessionCookie(value string, maxAge int) *http.Cookie {
	sameSite := m.cfg.SameSite
	if sameSite == 0 {
		sameSite = http.SameSiteStrictMode
	}
	return &http.Cookie{Name: CookieName, Value: value, Path: "/", HttpOnly: true, Secure: !m.cfg.InsecureHTTP, SameSite: sameSite, MaxAge: maxAge}
}
func (m *Manager) Counts() (sessions, ips int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.prune(m.cfg.Now())
	return len(m.sessions), len(m.attempts)
}
