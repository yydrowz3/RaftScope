package httpapi

import (
	"bufio"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"kvserver-demo/internal/admission"
	"kvserver-demo/internal/api"
	"kvserver-demo/internal/client"
	"kvserver-demo/internal/cluster"
	"kvserver-demo/internal/core"
	"kvserver-demo/internal/kv"
)

type successfulTarget struct{}

func (successfulTarget) Call(context.Context, core.NodeID, kv.Command) (kv.Result, error) {
	return kv.Result{Code: kv.OK}, nil
}

func TestMetricsRejectsAndHTTPSSEReset(t *testing.T) {
	s, cookie, c := apiFixture(t, cluster.Config{WrapTarget: func(client.Target) client.Target { return successfulTarget{} }})
	// Freeze only admission time so its token budget cannot refill during the test.
	now := time.Now()
	s.KV.Close()
	s.KV = admission.NewExecutor(c, admission.New(func() time.Time { return now }))
	expectCode(t, request(s, "GET", "/api/kv?key=a", "", nil, ""), 401, api.Unauthorized)
	expectCode(t, request(s, "GET", "/api/kv?key=", "", cookie, ""), 400, api.InvalidArgument)
	if got := c.State().Metrics; got != (api.KVMetrics{WindowSeconds: 5}) {
		t.Fatal("entry rejection changed metrics", got)
	}
	for range admission.Burst {
		if w := request(s, "GET", "/api/kv?key=a", "", cookie, ""); w.Code != 200 {
			t.Fatal(w.Body)
		}
	}
	expectCode(t, request(s, "GET", "/api/kv?key=a", "", cookie, ""), 429, api.RateLimited)
	want := api.KVMetrics{WindowSeconds: 5, CompletedQPS: 2, SuccessQPS: 2}
	if got := c.State().Metrics; got != want {
		t.Fatal("rate rejection changed metrics", got)
	}
	w := request(s, "GET", "/api/state", "", nil, "")
	var state api.ClusterState
	if err := json.Unmarshal(w.Body.Bytes(), &state); err != nil || w.Code != 200 || state.Metrics != want {
		t.Fatal("HTTP metrics", w.Body, err)
	}
	server := httptest.NewServer(s)
	defer server.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "GET", server.URL+"/api/events", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := server.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	scanner := bufio.NewScanner(resp.Body)
	readState := func(name string) api.ClusterState {
		t.Helper()
		found := false
		for scanner.Scan() {
			line := scanner.Text()
			if strings.HasPrefix(line, "event: ") {
				found = line == "event: "+name
			}
			if found && strings.HasPrefix(line, "data: ") {
				var result api.ClusterState
				if err := json.Unmarshal([]byte(strings.TrimPrefix(line, "data: ")), &result); err != nil {
					t.Fatal(err)
				}
				return result
			}
		}
		t.Fatalf("missing SSE %s: %v", name, scanner.Err())
		return api.ClusterState{}
	}
	if streamed := readState("state"); streamed.Metrics != state.Metrics || streamed.ClusterID != state.ClusterID {
		t.Fatal("HTTP/SSE metrics differ", streamed.Metrics, state.Metrics)
	}
	w = request(s, "POST", "/api/cluster/reset", "", cookie, "http://demo.test")
	if err := json.Unmarshal(w.Body.Bytes(), &state); err != nil || w.Code != 200 || state.Metrics != (api.KVMetrics{WindowSeconds: 5}) {
		t.Fatal("HTTP reset metrics", w.Body, err)
	}
	if streamed := readState("reset"); streamed.Metrics != state.Metrics || streamed.ClusterID != state.ClusterID {
		t.Fatal("SSE reset metrics", streamed)
	}
}
