package httpapi

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"kvserver-demo/internal/core"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"kvserver-demo/internal/api"
	"kvserver-demo/internal/auth"
	"kvserver-demo/internal/cluster"
	"kvserver-demo/internal/observe"
)

func waitFor(t *testing.T, condition func() bool) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	tick := time.NewTicker(time.Millisecond)
	defer tick.Stop()
	for !condition() {
		select {
		case <-ctx.Done():
			t.Fatal("condition deadline")
		case <-tick.C:
		}
	}
}
func TestSSEInitialFlushLimitsAndDisconnect(t *testing.T) {
	c, err := cluster.New(cluster.Config{Seed: 39})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	h := observe.New(c)
	defer h.Close()
	server := httptest.NewServer(NewHandler(Options{Observer: h, Auth: auth.Config{PublicOrigin: "https://frontend.test"}}))
	defer server.Close()
	var responses []*http.Response
	for i := 0; i < 20; i++ {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		req, _ := http.NewRequestWithContext(ctx, "GET", server.URL+"/api/events", nil)
		req.Header.Set("Origin", "https://frontend.test")
		resp, err := server.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		responses = append(responses, resp)
		if resp.Header.Get("Access-Control-Allow-Origin") != "https://frontend.test" || resp.Header.Get("Access-Control-Allow-Credentials") != "true" {
			t.Fatal(resp.Header)
		}
		if resp.Header.Get("Content-Type") != "text/event-stream" {
			t.Fatal(resp.Header)
		}
		reader := bufio.NewReader(resp.Body)
		line, err := reader.ReadString('\n')
		if err != nil || line != "event: state\n" {
			t.Fatal(line, err)
		}
		line, err = reader.ReadString('\n')
		var state api.ClusterState
		if err != nil || json.Unmarshal([]byte(strings.TrimPrefix(line, "data: ")), &state) != nil || len(state.Nodes) != core.NodeCount || state.Scenario.Status != api.ScenarioIdle {
			t.Fatal(line, err)
		}
		if line, err = reader.ReadString('\n'); err != nil || line != "retry: 1000\n" {
			t.Fatal("missing reconnect interval", line, err)
		}
	}
	resp, err := server.Client().Get(server.URL + "/api/events")
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != 429 {
		t.Fatal(resp.Status)
	}
	resp.Body.Close()
	for _, resp := range responses {
		resp.Body.Close()
	}
	waitFor(t, func() bool { n, _ := h.Counts(); return n == 0 })
	w := request(NewHandler(Options{Observer: h}), "GET", "/api/state", "", nil, "")
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"recentOperations":[]`) {
		t.Fatal(w.Body)
	}
}

func TestSSEAllowsAllOriginsWhenUnconfigured(t *testing.T) {
	c, err := cluster.New(cluster.Config{Seed: 41})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	h := observe.New(c)
	defer h.Close()
	handler := NewHandler(Options{Observer: h})
	defer handler.Close()
	server := httptest.NewServer(handler)
	defer server.Close()
	for _, origin := range []string{"https://first.test", "http://localhost:5174", "null", ""} {
		func() {
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			req, _ := http.NewRequestWithContext(ctx, "GET", server.URL+"/api/events", nil)
			req.Header.Set("Origin", origin)
			response, err := server.Client().Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer response.Body.Close()
			wantCredentials := "true"
			if origin == "" {
				wantCredentials = ""
			}
			if response.StatusCode != 200 || response.Header.Get("Access-Control-Allow-Origin") != origin || response.Header.Get("Access-Control-Allow-Credentials") != wantCredentials || !strings.Contains(strings.Join(response.Header.Values("Vary"), ","), "Origin") {
				t.Fatal(origin, response.StatusCode, response.Header)
			}
			line, err := bufio.NewReader(response.Body).ReadString('\n')
			if err != nil || line != "event: state\n" {
				t.Fatal(origin, line, err)
			}
		}()
	}
}
func TestSSEResetAndClosure(t *testing.T) {
	c, err := cluster.New(cluster.Config{Seed: 4})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	h := observe.New(c)
	defer h.Close()
	server := httptest.NewServer(NewHandler(Options{Observer: h}))
	defer server.Close()
	resp, err := server.Client().Get(server.URL + "/api/events")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	old := h.State().ClusterID
	if _, err := c.Reset(); err != nil {
		t.Fatal(err)
	}
	h.Refresh()
	scanner := bufio.NewScanner(resp.Body)
	found := false
	for scanner.Scan() {
		if scanner.Text() == "event: reset" {
			found = true
		}
		if found && strings.HasPrefix(scanner.Text(), "data: ") {
			var state api.ClusterState
			json.Unmarshal([]byte(strings.TrimPrefix(scanner.Text(), "data: ")), &state)
			if state.ClusterID == old {
				t.Fatal("stale reset")
			}
			break
		}
	}
	if !found {
		t.Fatal("missing reset", scanner.Err())
	}
	waitFor(t, func() bool { n, _ := h.Counts(); return n == 0 })
}

// pipeListener supplies an unbuffered connection to a real HTTP server, making
// a client that never reads a deterministic stalled SSE socket.
type pipeListener struct {
	net.Listener
	conn net.Conn
	once sync.Once
}

func (l *pipeListener) Accept() (net.Conn, error) {
	var first net.Conn
	l.once.Do(func() { first = l.conn })
	if first != nil {
		return first, nil
	}
	return l.Listener.Accept()
}

type deadlineProbe struct {
	net.Conn
	deadlines chan time.Time
	failures  chan error
}

func (c *deadlineProbe) SetWriteDeadline(deadline time.Time) error {
	select {
	case c.deadlines <- deadline:
	default:
	}
	return c.Conn.SetWriteDeadline(deadline)
}

func (c *deadlineProbe) Write(data []byte) (int, error) {
	n, err := c.Conn.Write(data)
	if err != nil {
		select {
		case c.failures <- err:
		default:
		}
	}
	return n, err
}

func TestSSEStalledSocketDeadlineThroughGin(t *testing.T) {
	business, err := cluster.New(cluster.Config{Seed: 719})
	if err != nil {
		t.Fatal(err)
	}
	defer business.Close()
	hub := observe.New(business)
	handler := NewHandler(Options{Observer: hub})
	defer handler.Close()
	serverConn, clientConn := net.Pipe()
	defer clientConn.Close()
	probe := &deadlineProbe{Conn: serverConn, deadlines: make(chan time.Time, 8), failures: make(chan error, 1)}
	server := httptest.NewUnstartedServer(handler)
	server.Listener = &pipeListener{Listener: server.Listener, conn: probe}
	server.Start()
	defer server.Close()
	// Fail safely if the deadline stops reaching the actual socket.
	defer serverConn.Close()
	if err := clientConn.SetWriteDeadline(time.Now().Add(3 * time.Second)); err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(clientConn, "GET /api/events HTTP/1.1\r\nHost: demo.test\r\n\r\n"); err != nil {
		t.Fatal(err)
	}
	select {
	case deadline := <-probe.deadlines:
		if remaining := time.Until(deadline); remaining <= 0 || remaining > 2*time.Second {
			t.Fatalf("SSE write deadline remaining=%v", remaining)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("Gin writer did not forward the SSE deadline")
	}
	// Do not read the response. Its initial Flush must expire at the socket.
	select {
	case err := <-probe.failures:
		if timeout, ok := err.(net.Error); !ok || !timeout.Timeout() {
			t.Fatalf("stalled write error=%v; want timeout", err)
		}
	case <-time.After(4 * time.Second):
		t.Fatal("stalled SSE write outlived its deadline")
	}
	waitFor(t, func() bool { count, _ := hub.Counts(); return count == 0 })
}
