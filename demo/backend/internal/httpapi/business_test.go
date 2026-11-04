package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"kvserver-demo/internal/api"
	"kvserver-demo/internal/auth"
	"kvserver-demo/internal/client"
	"kvserver-demo/internal/cluster"
	"kvserver-demo/internal/core"
	"kvserver-demo/internal/kv"
	"kvserver-demo/internal/observe"
	"kvserver-demo/internal/transport"
)

func apiFixture(t *testing.T, cfg cluster.Config) (*Server, *http.Cookie, *cluster.Cluster) {
	t.Helper()
	c, err := cluster.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	h := observe.New(c)
	t.Cleanup(h.Close)
	s := NewHandler(Options{Auth: auth.Config{Password: "secret", InsecureHTTP: true}, Cluster: c, Observer: h})
	t.Cleanup(s.Close)
	w := request(s, "POST", "/api/auth/login", `{"password":"secret"}`, nil, "http://demo.test")
	if w.Code != 200 {
		t.Fatal(w.Body)
	}
	return s, w.Result().Cookies()[0], c
}
func TestKVRoutesAndControls(t *testing.T) {
	s, cookie, c := apiFixture(t, cluster.Config{Seed: 711})
	w := request(s, "PUT", "/api/kv", `{"key":"hello","value":"你好","version":"0"}`, cookie, "http://demo.test")
	if w.Code != 200 {
		t.Fatal(w.Body)
	}
	var put api.KVResponse
	json.Unmarshal(w.Body.Bytes(), &put)
	if put.Version != 1 || put.Value != "你好" || put.RequestID == "" || put.ClusterID == "" {
		t.Fatal(put)
	}
	w = request(s, "GET", "/api/kv?key=hello", "", cookie, "")
	var get api.KVResponse
	json.Unmarshal(w.Body.Bytes(), &get)
	if w.Code != 200 || get.Version != 1 || get.Value != put.Value || get.RequestID == put.RequestID {
		t.Fatal(w.Body)
	}
	expectCode(t, request(s, "GET", "/api/kv?key=missing", "", cookie, ""), 404, api.NoKey)
	expectCode(t, request(s, "PUT", "/api/kv", `{"key":"hello","value":"x","version":"0"}`, cookie, "http://demo.test"), 409, api.VersionConflict)
	for _, path := range []string{"/api/nodes/0/stop", "/api/nodes/0/stop", "/api/nodes/0/start", "/api/nodes/0/start", "/api/nodes/3/stop", "/api/nodes/3/start", "/api/nodes/4/stop", "/api/nodes/4/start"} {
		if w := request(s, "POST", path, "", cookie, "http://demo.test"); w.Code != 200 {
			t.Fatal(w.Body)
		}
	}
	links := c.State().Network.Links
	links[0][1], links[1][0] = false, false
	encoded, err := json.Marshal(api.NetworkRequest{Links: api.NetworkMatrix(links)})
	if err != nil {
		t.Fatal(err)
	}
	matrix := string(encoded)
	w = request(s, "PUT", "/api/network", matrix, cookie, "http://demo.test")
	if w.Code != 200 || c.State().Network.Links[0][1] {
		t.Fatal(w.Body)
	}
	old := c.State().ClusterID
	w = request(s, "POST", "/api/cluster/reset", "", cookie, "http://demo.test")
	var state api.ClusterState
	json.Unmarshal(w.Body.Bytes(), &state)
	if w.Code != 200 || state.ClusterID == old || len(state.RecentOperations) != 0 || !state.Network.Links[0][1] {
		t.Fatal(w.Body)
	}
}
func TestBusinessValidation(t *testing.T) {
	s, cookie, _ := apiFixture(t, cluster.Config{Seed: 712})
	for _, body := range []string{`{}`, `null`, `{"key":"a","value":"v"}`, `{"key":"a","value":"v","version":0}`, `{"key":"a","value":"v","version":null}`, `{"key":"a","value":"v","version":"01"}`, `{"key":"a","value":"v","version":"+1"}`, `{"key":"a","value":"v","version":"18446744073709551616"}`, `{"key":"a","value":"v","version":"-1"}`, `{"key":"a","value":"v","version":"1.0"}`, `{"key":"a","value":"v","version":"0","other":1}`, `{"key":"a","value":"v","version":"0"} {}`, `{"key":"","value":"v","version":"0"}`, `{"key":"a","value":"` + strings.Repeat("字", 342) + `","version":"0"}`} {
		expectCode(t, request(s, "PUT", "/api/kv", body, cookie, "http://demo.test"), 400, api.InvalidArgument)
	}
	for _, query := range []string{"", "?key=a&key=b", "?key=", "?key=%zz"} {
		expectCode(t, request(s, "GET", "/api/kv"+query, "", cookie, ""), 400, api.InvalidArgument)
	}
	for _, id := range []string{"5", "-1", "00", "01", "+1", "1.0", "a", "999999999999999999999"} {
		expectCode(t, request(s, "POST", "/api/nodes/"+id+"/start", "", cookie, "http://demo.test"), 400, api.InvalidArgument)
	}
	for _, body := range []string{`{}`, `{"links":null}`, `{"links":[[true]]}`, `{"links":[[true,true,true],[true,true,true],[true,true,true],[true,true,true]]}`, `{"links":[[true,false,true],[true,true,true],[true,true,true]]}`, `{"links":[[false,true,true],[true,true,true],[true,true,true]]}`, `{"links":[[true,null,true],[true,true,true],[true,true,true]]}`, `{"links":[[true,1,true],[true,true,true],[true,true,true]]}`} {
		expectCode(t, request(s, "PUT", "/api/network", body, cookie, "http://demo.test"), 400, api.InvalidArgument)
	}
	// Max uint64 is a valid wire version and reaches deterministic conflict handling.
	expectCode(t, request(s, "PUT", "/api/kv", `{"key":"new","value":"","version":"18446744073709551615"}`, cookie, "http://demo.test"), 409, api.VersionConflict)
}
func TestTimeoutCancellationAndHealth(t *testing.T) {
	s, cookie, c := apiFixture(t, cluster.Config{Seed: 714})
	for i := 0; i < core.NodeCount; i++ {
		c.StopNode(core.NodeID(i))
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	r := httptest.NewRequest("GET", "http://demo.test/api/kv?key=a", nil).WithContext(ctx)
	r.AddCookie(cookie)
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	expectCode(t, w, 504, api.Timeout)
	waitFor(t, func() bool { return c.Stats().ActiveRequests == 0 })
	if w := request(s, "GET", "/healthz", "", nil, ""); w.Code != 200 {
		t.Fatal(w.Body)
	}
	// Cancellation while waiting for control admission cannot execute the action later.
	s.control <- struct{}{}
	cancelled, stop := context.WithCancel(context.Background())
	stop()
	r = httptest.NewRequest("POST", "http://demo.test/api/nodes/0/start", nil).WithContext(cancelled)
	r.AddCookie(cookie)
	r.Header.Set("Origin", "http://demo.test")
	w = httptest.NewRecorder()
	s.ServeHTTP(w, r)
	<-s.control
	expectCode(t, w, 504, api.Timeout)
	if c.State().Nodes[0].Running {
		t.Fatal("cancelled control ran")
	}
}

type droppingTarget struct {
	client.Target
	drop atomic.Bool
}

func (d *droppingTarget) Call(ctx context.Context, id core.NodeID, command kv.Command) (kv.Result, error) {
	result, err := d.Target.Call(ctx, id, command)
	if err == nil && result.Code == kv.OK && command.Operation == kv.Put && d.drop.CompareAndSwap(false, true) {
		return kv.Result{}, &transport.CallError{Delivery: transport.OutcomeUnknown, Cause: context.DeadlineExceeded}
	}
	return result, err
}
func TestHTTPWriteUnknown(t *testing.T) {
	s, cookie, c := apiFixture(t, cluster.Config{Seed: 713, WrapTarget: func(target client.Target) client.Target { return &droppingTarget{Target: target} }})
	expectCode(t, request(s, "PUT", "/api/kv", `{"key":"uncertain","value":"applied","version":"0"}`, cookie, "http://demo.test"), 504, api.WriteUnknown)
	w := request(s, "GET", "/api/kv?key=uncertain", "", cookie, "")
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"version":"1"`) {
		t.Fatal(w.Body)
	}
	if c.State().RecentOperations[0].Result.Code != client.WriteUnknown {
		t.Fatal("history lost uncertainty")
	}
}

func TestFiveNodeStateAndNetworkValidation(t *testing.T) {
	s, cookie, c := apiFixture(t, cluster.Config{Seed: 715})
	w := request(s, "GET", "/api/state", "", nil, "")
	var state api.ClusterState
	if err := json.Unmarshal(w.Body.Bytes(), &state); err != nil {
		t.Fatal(err)
	}
	if w.Code != 200 || len(state.Nodes) != 5 || len(state.Network.Links) != 5 {
		t.Fatal(w.Body)
	}
	for id, node := range state.Nodes {
		if int(node.ID) != id || !node.Running {
			t.Fatal(state.Nodes)
		}
	}
	full := func() [][]any {
		links := make([][]any, core.NodeCount)
		for i := range links {
			links[i] = make([]any, core.NodeCount)
			for j := range links[i] {
				links[i][j] = true
			}
		}
		return links
	}
	cases := []struct {
		name   string
		change func([][]any) [][]any
	}{
		{"short rows", func(m [][]any) [][]any { return m[:len(m)-1] }},
		{"extra rows", func(m [][]any) [][]any { return append(m, m[0]) }},
		{"short columns", func(m [][]any) [][]any { m[4] = m[4][:4]; return m }},
		{"extra columns", func(m [][]any) [][]any { m[4] = append(m[4], true); return m }},
		{"null row", func(m [][]any) [][]any { m[4] = nil; return m }},
		{"null cell", func(m [][]any) [][]any { m[4][3] = nil; return m }},
		{"numeric cell", func(m [][]any) [][]any { m[4][3] = 1; return m }},
		{"asymmetric", func(m [][]any) [][]any { m[4][3] = false; return m }},
		{"false diagonal", func(m [][]any) [][]any { m[4][4] = false; return m }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			before := c.State().Network.Links
			data, err := json.Marshal(map[string]any{"links": tc.change(full())})
			if err != nil {
				t.Fatal(err)
			}
			expectCode(t, request(s, "PUT", "/api/network", string(data), cookie, "http://demo.test"), 400, api.InvalidArgument)
			if c.State().Network.Links != before {
				t.Fatal("invalid request changed network")
			}
		})
	}
	for _, id := range []int{3, 4} {
		for _, action := range []string{"stop", "start"} {
			w := request(s, "POST", "/api/nodes/"+strconv.Itoa(id)+"/"+action, "", cookie, "http://demo.test")
			if w.Code != 200 || c.State().Nodes[id].Running != (action == "start") {
				t.Fatal(w.Body)
			}
		}
	}
}
