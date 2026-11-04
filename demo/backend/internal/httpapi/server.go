// Package httpapi owns same-origin HTTP routing and JSON errors.
package httpapi

import (
	"encoding/json"
	"io"
	"net/http"

	"kvserver-demo/internal/api"
	"kvserver-demo/internal/auth"
	"kvserver-demo/internal/observe"
)

type Options struct {
	Auth     auth.Config
	Observer *observe.Hub
	Cluster  Business
}
type Server struct {
	mux      *http.ServeMux
	auth     *auth.Manager
	observer *observe.Hub
	cluster  Business
	control  chan struct{}
}

func NewHandler(options ...Options) *Server {
	var opts Options
	if len(options) > 0 {
		opts = options[0]
	}
	s := &Server{mux: http.NewServeMux(), auth: auth.New(opts.Auth), observer: opts.Observer, cluster: opts.Cluster, control: make(chan struct{}, 1)}
	s.mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, 200, api.HealthResponse{Status: "ok"}) })
	if s.observer != nil {
		s.mux.HandleFunc("GET /api/state", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, 200, s.observer.State()) })
		s.mux.HandleFunc("GET /api/events", s.events)
	}
	s.mux.HandleFunc("GET /api/auth/session", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, 200, s.auth.Session(r)) })
	s.mux.HandleFunc("POST /api/auth/login", s.login)
	s.mux.Handle("POST /api/auth/logout", s.admin(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.auth.Logout(w, r)
		writeJSON(w, 200, s.auth.Session(r))
	})))
	// Reserve protected routes until business handlers are attached in 04.3/06.
	for _, pattern := range []string{"POST /api/scenarios", "DELETE /api/scenarios/current"} {
		s.mux.Handle(pattern, s.admin(http.NotFoundHandler()))
	}
	if s.cluster != nil {
		s.mux.Handle("GET /api/kv", s.admin(http.HandlerFunc(s.get)))
		s.mux.Handle("PUT /api/kv", s.admin(http.HandlerFunc(s.put)))
		s.mux.Handle("POST /api/nodes/{id}/start", s.admin(http.HandlerFunc(s.nodeControl)))
		s.mux.Handle("POST /api/nodes/{id}/stop", s.admin(http.HandlerFunc(s.nodeControl)))
		s.mux.Handle("PUT /api/network", s.admin(http.HandlerFunc(s.network)))
		s.mux.Handle("POST /api/cluster/reset", s.admin(http.HandlerFunc(s.reset)))
	} else {
		for _, pattern := range []string{"GET /api/kv", "PUT /api/kv", "POST /api/nodes/{id}/start", "POST /api/nodes/{id}/stop", "PUT /api/network", "POST /api/cluster/reset"} {
			s.mux.Handle(pattern, s.admin(http.NotFoundHandler()))
		}
	}
	return s
}
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) { s.mux.ServeHTTP(w, r) }
func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
func writeError(w http.ResponseWriter, code api.ErrorCode) {
	status := http.StatusConflict
	message := "请求未完成"
	switch code {
	case api.Unauthorized:
		status = 401
		message = "请登录管理员并从同源页面操作"
	case api.AdminUnavailable:
		status = 503
		message = "尚未配置管理员密码"
	case api.InvalidArgument:
		status = 400
		message = "请求参数不合法"
	case api.RateLimited:
		status = 429
		message = "请求过于频繁，请稍后重试"
	case api.CapacityExceeded:
		status = 429
		message = "资源容量已达上限"
	case api.NoKey:
		status = 404
		message = "键不存在"
	case api.VersionConflict:
		message = "版本冲突，请重新读取"
	case api.Timeout:
		status = 504
		message = "请求超时"
	case api.WriteUnknown:
		status = 504
		message = "写入结果未知，请重新读取核对"
	}
	writeJSON(w, status, api.Error{Code: code, Message: message})
}
func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 8*1024)
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if err := d.Decode(v); err != nil {
		writeError(w, api.InvalidArgument)
		return false
	}
	if err := d.Decode(new(any)); err != io.EOF {
		writeError(w, api.InvalidArgument)
		return false
	}
	return true
}
func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	if !s.auth.Session(r).AdminConfigured {
		writeError(w, api.AdminUnavailable)
		return
	}
	if !s.auth.SameOrigin(r) {
		writeError(w, api.Unauthorized)
		return
	}
	var req struct {
		Password *string `json:"password"`
	}
	if !decode(w, r, &req) {
		return
	}
	if req.Password == nil {
		writeError(w, api.InvalidArgument)
		return
	}
	if code := s.auth.Login(w, r, *req.Password); code != "" {
		writeError(w, code)
		return
	}
	// Query using the issued cookie without exposing its value in a JSON response.
	r.Header.Del("Cookie")
	for _, c := range w.Header().Values("Set-Cookie") {
		h := http.Header{"Set-Cookie": []string{c}}
		response := http.Response{Header: h}
		for _, cookie := range response.Cookies() {
			r.AddCookie(cookie)
		}
	}
	writeJSON(w, 200, s.auth.Session(r))
}
func (s *Server) admin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		session := s.auth.Session(r)
		if !session.AdminConfigured {
			writeError(w, api.AdminUnavailable)
			return
		}
		if !session.Authenticated || (r.Method != "GET" && !s.auth.SameOrigin(r)) {
			writeError(w, api.Unauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}
