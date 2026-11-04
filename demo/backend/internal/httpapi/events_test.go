package httpapi

import (
	"bufio"
	"context"
	"encoding/json"
	"kvserver-demo/internal/core"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"kvserver-demo/internal/api"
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
	server := httptest.NewServer(NewHandler(Options{Observer: h}))
	defer server.Close()
	var responses []*http.Response
	for i := 0; i < 20; i++ {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		req, _ := http.NewRequestWithContext(ctx, "GET", server.URL+"/api/events", nil)
		resp, err := server.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		responses = append(responses, resp)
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
