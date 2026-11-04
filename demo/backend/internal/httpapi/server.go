// Package httpapi owns same-origin HTTP routing and JSON errors.
package httpapi

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"sync"
	"time"
	"unicode/utf8"

	"kvserver-demo/internal/admission"
	"kvserver-demo/internal/api"
	"kvserver-demo/internal/auth"
	"kvserver-demo/internal/observe"
)

type Options struct {
	Auth     auth.Config
	Observer *observe.Hub
	Cluster  Business
	KV       *admission.Executor
	Logger   *slog.Logger
	Static   http.Handler
}
type Server struct {
	mux      *http.ServeMux
	auth     *auth.Manager
	observer *observe.Hub
	cluster  Business
	control  chan struct{}
	KV       *admission.Executor
	logger   *slog.Logger
	ctx      context.Context
	cancel   context.CancelFunc
	mu       sync.Mutex
	closing  bool
	requests sync.WaitGroup
	stop     sync.Once
	done     chan struct{}
}

func NewHandler(options ...Options) *Server {
	var opts Options
	if len(options) > 0 {
		opts = options[0]
	}
	s := &Server{mux: http.NewServeMux(), auth: auth.New(opts.Auth), observer: opts.Observer, cluster: opts.Cluster, control: make(chan struct{}, 1)}
	s.ctx, s.cancel = context.WithCancel(context.Background())
	s.done = make(chan struct{})
	s.KV = opts.KV
	if s.KV == nil && s.cluster != nil {
		s.KV = admission.NewExecutor(s.cluster, nil)
	}
	s.logger = opts.Logger
	if s.logger == nil {
		s.logger = slog.New(slog.NewJSONHandler(io.Discard, nil))
	}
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
	s.mux.Handle("POST /api/scenarios", s.admin(http.HandlerFunc(s.startScenario)))
	s.mux.Handle("DELETE /api/scenarios/current", s.admin(http.HandlerFunc(s.cancelScenario)))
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
	if opts.Static != nil {
		s.mux.Handle("/", opts.Static)
	}
	return s
}
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	admitted := false
	record := &responseLog{ResponseWriter: w, requestID: rand.Text(), result: "OK"}
	record.Header().Set("X-Request-ID", record.requestID)
	defer func() {
		if admitted {
			defer s.requests.Done()
		}
		if record.clusterID == "" && s.observer != nil {
			record.clusterID = s.observer.ClusterID()
		}
		s.logger.Info("HTTP request", "requestId", record.requestID, "clusterId", record.clusterID, "route", r.Pattern, "method", r.Method, "code", record.result, "status", record.status, "durationMs", time.Since(start).Milliseconds())
	}()
	s.mu.Lock()
	if s.closing {
		s.mu.Unlock()
		writeError(record, api.Timeout)
		return
	}
	s.requests.Add(1)
	admitted = true
	s.mu.Unlock()
	ctx, cancel := context.WithCancel(r.Context())
	stop := context.AfterFunc(s.ctx, cancel)
	defer func() { stop(); cancel() }()
	if s.ctx.Err() != nil {
		cancel()
	}
	if r.URL.Path != "/api/events" {
		var bounded context.CancelFunc
		ctx, bounded = context.WithTimeout(ctx, 5*time.Second)
		defer bounded()
	}
	r = r.WithContext(ctx)
	r.Body = http.MaxBytesReader(record, r.Body, 8*1024)
	data, err := io.ReadAll(r.Body)
	if err != nil || r.ContentLength > 8*1024 {
		writeError(record, api.InvalidArgument)
		return
	}
	if ctx.Err() != nil {
		writeError(record, api.Timeout)
		return
	}
	r.Body = io.NopCloser(bytes.NewReader(data))
	s.mux.ServeHTTP(record, r)
}

// BeginShutdown prevents admission before cancellation, then retires streams.
func (s *Server) BeginShutdown() {
	s.stop.Do(func() {
		s.mu.Lock()
		s.closing = true
		s.cancel()
		s.mu.Unlock()
		if runner, ok := s.cluster.(scenarioController); ok {
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			_, _ = runner.CancelScenario(ctx)
			cancel()
		}
		if s.KV != nil {
			s.KV.Close()
		}
		if s.observer != nil {
			s.observer.Close()
		}
		go func() { s.requests.Wait(); close(s.done) }()
	})
}
func (s *Server) Close() { s.BeginShutdown(); <-s.done }
func (s *Server) ActiveRequests() int {
	if s.KV == nil {
		return 0
	}
	return s.KV.Active()
}

type responseLog struct {
	http.ResponseWriter
	requestID, clusterID, result string
	status                       int
}

func (w *responseLog) Unwrap() http.ResponseWriter { return w.ResponseWriter }
func (w *responseLog) WriteHeader(status int) {
	if w.status == 0 {
		w.status = status
		w.ResponseWriter.WriteHeader(status)
	}
}
func (w *responseLog) Write(data []byte) (int, error) {
	if w.status == 0 {
		w.WriteHeader(200)
	}
	return w.ResponseWriter.Write(data)
}
func metadata(w http.ResponseWriter, requestID, clusterID string) {
	if record, ok := w.(*responseLog); ok {
		record.requestID = requestID
		record.clusterID = clusterID
		record.Header().Set("X-Request-ID", requestID)
	}
}
func writeJSON(w http.ResponseWriter, status int, value any) {
	if record, ok := w.(*responseLog); ok {
		if e, ok := value.(api.Error); ok {
			record.result = string(e.Code)
		}
	}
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
	case api.ScenarioBusy:
		message = "演示正在占用集群控制权"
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
	data, err := io.ReadAll(r.Body)
	if err != nil || !utf8.Valid(data) {
		writeError(w, api.InvalidArgument)
		return false
	}
	d := json.NewDecoder(bytes.NewReader(data))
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

// Resources exposes bounded caches and active budgets for lifecycle checks.
type Resources struct {
	Sessions, LoginIPs, Connections, Events, InFlightKV int
	RecentOperations, MaxNodeLogs, MaxNodeKeys          int
}

func (s *Server) Resources() Resources {
	var result Resources
	result.Sessions, result.LoginIPs = s.auth.Counts()
	result.InFlightKV = s.ActiveRequests()
	if s.observer != nil {
		result.Connections, result.Events = s.observer.Counts()
		state := s.observer.State()
		result.RecentOperations = len(state.RecentOperations)
		for _, n := range state.Nodes {
			result.MaxNodeLogs = max(result.MaxNodeLogs, len(n.Logs))
			result.MaxNodeKeys = max(result.MaxNodeKeys, len(n.KV))
		}
	}
	return result
}
