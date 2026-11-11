// Package httpapi owns HTTP routing, credentialed CORS and JSON errors.
package httpapi

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"io"
	"net/http"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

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
	Logger   *zap.Logger
	Static   http.Handler
}
type Server struct {
	router   *gin.Engine
	auth     *auth.Manager
	observer *observe.Hub
	cluster  Business
	control  chan struct{}
	KV       *admission.Executor
	logger   *zap.Logger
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
	s := &Server{router: gin.New(), auth: auth.New(opts.Auth), observer: opts.Observer, cluster: opts.Cluster, control: make(chan struct{}, 1)}
	s.ctx, s.cancel = context.WithCancel(context.Background())
	s.done = make(chan struct{})
	s.KV = opts.KV
	if s.KV == nil && s.cluster != nil {
		s.KV = admission.NewExecutor(s.cluster, nil)
	}
	s.logger = opts.Logger
	if s.logger == nil {
		s.logger = zap.NewNop()
	}
	s.router.RedirectTrailingSlash = false
	s.router.RedirectFixedPath = false
	s.router.HandleMethodNotAllowed = true
	// auth.Manager owns the configured proxy chain and login IP limits.
	_ = s.router.SetTrustedProxies(nil)
	s.router.Use(s.cors, s.requestLog, s.requestContext)
	s.routes(opts.Static)
	return s
}

func (s *Server) routes(static http.Handler) {
	public := s.router.Group("")
	get := func(group *gin.RouterGroup, path string, handler gin.HandlerFunc) {
		group.GET(path, handler)
		group.HEAD(path, handler)
	}
	get(public, "/healthz", func(c *gin.Context) { writeJSON(c, 200, api.HealthResponse{Status: "ok"}) })
	if s.observer != nil {
		get(public, "/api/state", func(c *gin.Context) { writeJSON(c, 200, s.observer.State()) })
		get(public, "/api/events", s.events)
	}
	get(public, "/api/auth/session", func(c *gin.Context) { writeJSON(c, 200, s.auth.Session(c.Request)) })
	public.POST("/api/auth/login", s.login)

	admin := s.router.Group("/api", s.admin)
	admin.POST("/auth/logout", func(c *gin.Context) {
		s.auth.Logout(c.Writer, c.Request)
		writeJSON(c, 200, s.auth.Session(c.Request))
	})
	admin.POST("/scenarios", s.startScenario)
	admin.DELETE("/scenarios/current", s.cancelScenario)
	for _, route := range []struct {
		method, path string
		handler      gin.HandlerFunc
	}{
		{http.MethodGet, "/kv", s.get},
		{http.MethodPut, "/kv", s.put},
		{http.MethodPost, "/nodes/:id/start", s.nodeControl},
		{http.MethodPost, "/nodes/:id/stop", s.nodeControl},
		{http.MethodPut, "/network", s.network},
		{http.MethodPost, "/cluster/reset", s.reset},
	} {
		handler := route.handler
		if s.cluster == nil {
			handler = notFound
		}
		if route.method == http.MethodGet {
			get(admin, route.path, handler)
		} else {
			admin.Handle(route.method, route.path, handler)
		}
	}
	s.router.NoMethod(func(c *gin.Context) {
		// Gin supplies Allow from the registered methods.
		http.Error(c.Writer, "Method Not Allowed", http.StatusMethodNotAllowed)
	})
	s.router.NoRoute(func(c *gin.Context) {
		if static == nil {
			notFound(c)
			return
		}
		// NoRoute starts with 404; let the static handler choose its status.
		c.Status(http.StatusOK)
		static.ServeHTTP(c.Writer, c.Request)
	})
}

func notFound(c *gin.Context) { http.NotFound(c.Writer, c.Request) }

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.router.ServeHTTP(w, r)
}

const (
	requestIDKey = "httpapi.requestId"
	clusterIDKey = "httpapi.clusterId"
	resultKey    = "httpapi.result"
)

func (s *Server) requestLog(c *gin.Context) {
	start := time.Now()
	admitted := false
	c.Set(requestIDKey, rand.Text())
	c.Set(resultKey, "OK")
	c.Header("X-Request-ID", c.GetString(requestIDKey))
	defer func() {
		if admitted {
			defer s.requests.Done()
		}
		clusterID := c.GetString(clusterIDKey)
		if clusterID == "" && s.observer != nil {
			clusterID = s.observer.ClusterID()
		}
		s.logger.Info("HTTP request",
			zap.String("requestId", c.GetString(requestIDKey)),
			zap.String("clusterId", clusterID),
			zap.String("route", c.FullPath()),
			zap.String("method", c.Request.Method),
			zap.String("code", c.GetString(resultKey)),
			zap.Int("status", c.Writer.Status()),
			zap.Int64("durationMs", time.Since(start).Milliseconds()))
	}()
	s.mu.Lock()
	if s.closing {
		s.mu.Unlock()
		writeError(c, api.Timeout)
		return
	}
	s.requests.Add(1)
	admitted = true
	s.mu.Unlock()
	c.Next()
}

func (s *Server) requestContext(c *gin.Context) {
	ctx, cancel := context.WithCancel(c.Request.Context())
	stop := context.AfterFunc(s.ctx, cancel)
	defer func() { stop(); cancel() }()
	if s.ctx.Err() != nil {
		cancel()
	}
	if c.Request.URL.Path != "/api/events" {
		var bounded context.CancelFunc
		ctx, bounded = context.WithTimeout(ctx, 5*time.Second)
		defer bounded()
	}
	c.Request = c.Request.WithContext(ctx)
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 8*1024)
	data, err := io.ReadAll(c.Request.Body)
	if err != nil || c.Request.ContentLength > 8*1024 {
		writeError(c, api.InvalidArgument)
		return
	}
	if ctx.Err() != nil {
		writeError(c, api.Timeout)
		return
	}
	c.Request.Body = io.NopCloser(bytes.NewReader(data))
	c.Next()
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

func metadata(c *gin.Context, requestID, clusterID string) {
	c.Set(requestIDKey, requestID)
	c.Set(clusterIDKey, clusterID)
	c.Header("X-Request-ID", requestID)
}
func writeJSON(c *gin.Context, status int, value any) {
	if e, ok := value.(api.Error); ok {
		c.Set(resultKey, string(e.Code))
	}
	c.Header("Content-Type", "application/json")
	c.Status(status)
	_ = json.NewEncoder(c.Writer).Encode(value)
}
func writeError(c *gin.Context, code api.ErrorCode) {
	c.Abort()
	status := http.StatusConflict
	message := "请求未完成"
	switch code {
	case api.Unauthorized:
		status = 401
		message = "请从已配置的前端页面登录管理员后操作"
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
	writeJSON(c, status, api.Error{Code: code, Message: message})
}
func decode(c *gin.Context, v any) bool {
	data, err := io.ReadAll(c.Request.Body)
	if err != nil || !utf8.Valid(data) {
		writeError(c, api.InvalidArgument)
		return false
	}
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if err := d.Decode(v); err != nil {
		writeError(c, api.InvalidArgument)
		return false
	}
	if err := d.Decode(new(any)); err != io.EOF {
		writeError(c, api.InvalidArgument)
		return false
	}
	return true
}
func (s *Server) login(c *gin.Context) {
	r := c.Request
	if !s.auth.Session(r).AdminConfigured {
		writeError(c, api.AdminUnavailable)
		return
	}
	if !s.auth.SameOrigin(r) {
		writeError(c, api.Unauthorized)
		return
	}
	var req struct {
		Password *string `json:"password"`
	}
	if !decode(c, &req) {
		return
	}
	if req.Password == nil {
		writeError(c, api.InvalidArgument)
		return
	}
	if code := s.auth.Login(c.Writer, r, *req.Password); code != "" {
		writeError(c, code)
		return
	}
	// Query using the issued cookie without exposing its value in a JSON response.
	r.Header.Del("Cookie")
	for _, value := range c.Writer.Header().Values("Set-Cookie") {
		h := http.Header{"Set-Cookie": []string{value}}
		response := http.Response{Header: h}
		for _, cookie := range response.Cookies() {
			r.AddCookie(cookie)
		}
	}
	writeJSON(c, 200, s.auth.Session(r))
}
func (s *Server) admin(c *gin.Context) {
	session := s.auth.Session(c.Request)
	if !session.AdminConfigured {
		writeError(c, api.AdminUnavailable)
		return
	}
	if !session.Authenticated || (c.Request.Method != http.MethodGet && !s.auth.SameOrigin(c.Request)) {
		writeError(c, api.Unauthorized)
		return
	}
	c.Next()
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
