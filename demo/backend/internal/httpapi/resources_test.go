package httpapi

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"

	"kvserver-demo/internal/admission"
	"kvserver-demo/internal/api"
	"kvserver-demo/internal/auth"
	"kvserver-demo/internal/cluster"
	"kvserver-demo/internal/core"
	"kvserver-demo/internal/kv"
	"kvserver-demo/internal/transport"
)

type blockedBusiness struct {
	started chan struct{}
}

func (b *blockedBusiness) Execute(ctx context.Context, command kv.Command) cluster.Outcome {
	b.started <- struct{}{}
	<-ctx.Done()
	return cluster.Outcome{ClusterID: "blocked", RequestID: "business-request", Result: kv.Result{Code: kv.Code("TIMEOUT")}}
}
func (b *blockedBusiness) State() cluster.State            { return cluster.State{ClusterID: "blocked"} }
func (b *blockedBusiness) StartNode(core.NodeID) error     { return nil }
func (b *blockedBusiness) StopNode(core.NodeID) error      { return nil }
func (b *blockedBusiness) SetLinks(transport.Matrix) error { return nil }
func (b *blockedBusiness) Reset() (string, error)          { return "blocked", nil }

func testJSONLogger(output io.Writer) *zap.Logger {
	return zap.New(zapcore.NewCore(
		zapcore.NewJSONEncoder(zap.NewProductionEncoderConfig()),
		zapcore.AddSync(output), zap.InfoLevel),
		zap.AddCaller(), zap.AddStacktrace(zap.ErrorLevel))
}

func TestHTTPBodyLimitsAndSanitizedLogs(t *testing.T) {
	s, cookie, _ := apiFixture(t, cluster.Config{Seed: 716})
	var output bytes.Buffer
	s.logger = testJSONLogger(&output)
	oversized := `{"key":"a","value":"` + strings.Repeat("x", 8192) + `","version":"0"}`
	expectCode(t, request(s, "PUT", "/api/kv", oversized, cookie, "http://demo.test"), 400, api.InvalidArgument)
	expectCode(t, request(s, "PUT", "/api/kv", "{\"key\":\"\xff\",\"value\":\"v\",\"version\":\"0\"}", cookie, "http://demo.test"), 400, api.InvalidArgument)
	secret := "do-not-log-full-value"
	if w := request(s, "PUT", "/api/kv", `{"key":"a","value":"`+secret+`","version":"0"}`, cookie, "http://demo.test"); w.Code != 200 {
		t.Fatal(w.Body)
	}
	request(s, "POST", "/api/nodes/2/stop", "", cookie, "http://demo.test")
	request(s, "POST", "/api/auth/login", `{"password":"do-not-log-password"}`, nil, "http://demo.test")
	logs := output.String()
	if strings.Contains(logs, secret) || strings.Contains(logs, "do-not-log-password") || strings.Contains(logs, cookie.Value) {
		t.Fatal("sensitive data in logs")
	}
	scanner := bufio.NewScanner(strings.NewReader(logs))
	foundControl := false
	for scanner.Scan() {
		var row map[string]any
		if json.Unmarshal(scanner.Bytes(), &row) != nil || row["requestId"] == "" || row["clusterId"] == "" || row["code"] == nil {
			t.Fatal(scanner.Text())
		}
		if ts, ok := row["ts"].(float64); !ok || ts <= 0 || row["level"] != "info" || row["msg"] == "" || row["caller"] == nil {
			t.Fatalf("invalid production log: %s", scanner.Text())
		}
		if row["msg"] == "HTTP request" {
			duration, ok := row["durationMs"].(float64)
			if !ok || duration < 0 || duration != float64(int64(duration)) || row["status"] == nil {
				t.Fatalf("invalid request metadata: %s", scanner.Text())
			}
		}
		if row["msg"] == "cluster control" {
			foundControl = true
		}
	}
	if err := scanner.Err(); err != nil {
		t.Fatal(err)
	}
	if !foundControl {
		t.Fatal("missing control audit")
	}
}
func TestHTTPRateAndConcurrencyLimits(t *testing.T) {
	b := &blockedBusiness{started: make(chan struct{}, 16)}
	var clockMu sync.Mutex
	now := time.Now()
	gate := admission.New(func() time.Time { clockMu.Lock(); defer clockMu.Unlock(); return now })
	executor := admission.NewExecutor(b, gate)
	s := NewHandler(Options{Auth: auth.Config{Password: "secret", InsecureHTTP: true}, Cluster: b, KV: executor})
	defer s.Close()
	login := request(s, "POST", "/api/auth/login", `{"password":"secret"}`, nil, "http://demo.test")
	cookie := login.Result().Cookies()[0]
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var wg sync.WaitGroup
	launch := func() {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r := httptest.NewRequest("GET", "http://demo.test/api/kv?key=a", nil).WithContext(ctx)
			r.AddCookie(cookie)
			s.ServeHTTP(httptest.NewRecorder(), r)
		}()
		select {
		case <-b.started:
		case <-time.After(2 * time.Second):
			t.Fatal("admission deadline")
		}
	}
	for range 10 {
		launch()
	}
	expectCode(t, request(s, "GET", "/api/kv?key=a", "", cookie, ""), 429, api.RateLimited)
	for range 6 {
		clockMu.Lock()
		now = now.Add(time.Second)
		clockMu.Unlock()
		launch()
	}
	expectCode(t, request(s, "GET", "/api/kv?key=a", "", cookie, ""), 429, api.CapacityExceeded)
	if executor.Active() != 16 {
		t.Fatal(executor.Active())
	}
	cancel()
	wg.Wait()
	if executor.Active() != 0 {
		t.Fatal(executor.Active())
	}
}
func TestTwentyStreamsWithOperationAndShutdown(t *testing.T) {
	s, cookie, c := apiFixture(t, cluster.Config{Seed: 715})
	server := httptest.NewServer(s)
	defer server.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	var readers sync.WaitGroup
	observed := make(chan struct{}, 20)
	defer readers.Wait()
	defer cancel()
	do := func(method, path, body string) *http.Response {
		t.Helper()
		r, err := http.NewRequestWithContext(ctx, method, server.URL+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		r.AddCookie(cookie)
		r.Header.Set("Origin", server.URL)
		resp, err := server.Client().Do(r)
		if err != nil {
			t.Fatal(err)
		}
		return resp
	}
	for range 20 {
		resp := do("GET", "/api/events", "")
		if resp.StatusCode != 200 || resp.Header.Get("Content-Type") != "text/event-stream" {
			resp.Body.Close()
			t.Fatalf("stream rejected: %s", resp.Status)
		}
		readers.Add(1)
		go func() {
			defer readers.Done()
			defer resp.Body.Close()
			scanner := bufio.NewScanner(resp.Body)
			scanner.Buffer(make([]byte, 4096), 1024*1024)
			seen := false
			for scanner.Scan() {
				line := scanner.Text()
				if seen || !strings.HasPrefix(line, "data: ") {
					continue
				}
				var state api.ClusterState
				if json.Unmarshal([]byte(strings.TrimPrefix(line, "data: ")), &state) == nil && len(state.Nodes) == core.NodeCount && state.Nodes[0].KV["twenty"].Value == "works" {
					observed <- struct{}{}
					seen = true
				}
			}
		}()
	}
	resp := do("GET", "/api/events", "")
	resp.Body.Close()
	if resp.StatusCode != 429 {
		t.Fatalf("21st connection: %s", resp.Status)
	}
	if n, _ := s.observer.Counts(); n != 20 {
		t.Fatal(n)
	}
	resp = do("PUT", "/api/kv", `{"key":"twenty","value":"works","version":"0"}`)
	resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("operation with 20 streams: %s", resp.Status)
	}
	for range 20 {
		select {
		case <-observed:
		case <-ctx.Done():
			t.Fatal("not all 20 real streams received the operation")
		}
	}
	resources := s.Resources()
	if resources.Sessions != 1 || resources.LoginIPs != 1 || resources.Connections != 20 || resources.Events > 500 || resources.InFlightKV != 0 || resources.RecentOperations != 1 || resources.MaxNodeLogs > 100 || resources.MaxNodeKeys > 100 {
		t.Fatal(resources)
	}
	// Leave a real HTTP request waiting for a majority, then cancel through shutdown.
	for id := 0; id < core.NodeCount; id++ {
		c.StopNode(core.NodeID(id))
	}
	resp = do("GET", "/healthz", "")
	resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatal("health depends on majority")
	}
	pending := make(chan error, 1)
	go func() {
		r, _ := http.NewRequestWithContext(ctx, "GET", server.URL+"/api/kv?key=twenty", nil)
		r.AddCookie(cookie)
		resp, err := server.Client().Do(r)
		if err == nil {
			io.Copy(io.Discard, resp.Body)
			resp.Body.Close()
		}
		pending <- err
	}()
	waitFor(t, func() bool { return c.Stats().ActiveRequests > 0 })
	s.BeginShutdown()
	s.Close()
	readers.Wait()
	if err := <-pending; err != nil {
		t.Fatal(err)
	}
	if n, _ := s.observer.Counts(); n != 0 || s.ActiveRequests() != 0 || c.Stats().ActiveRequests != 0 {
		t.Fatal("resources not released")
	}
	expectCode(t, request(s, "PUT", "/api/kv", `{}`, cookie, "http://demo.test"), 504, api.Timeout)
}

func TestBodyLimitAlsoAppliesToControl(t *testing.T) {
	s, cookie, c := apiFixture(t, cluster.Config{Seed: 717})
	expectCode(t, request(s, "POST", "/api/nodes/0/stop", strings.Repeat("x", 8193), cookie, "http://demo.test"), 400, api.InvalidArgument)
	if !c.State().Nodes[0].Running {
		t.Fatal("oversized control changed state")
	}
}
