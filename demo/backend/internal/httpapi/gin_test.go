package httpapi

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"kvserver-demo/internal/api"
	"kvserver-demo/internal/auth"
	"kvserver-demo/internal/cluster"
)

func TestGinRoutingCompatibility(t *testing.T) {
	for _, withStatic := range []bool{false, true} {
		t.Run(map[bool]string{false: "api", true: "static"}[withStatic], func(t *testing.T) {
			opts := Options{}
			if withStatic {
				var err error
				opts.Static, err = StaticHandler(fstest.MapFS{"index.html": {Data: []byte("console")}})
				if err != nil {
					t.Fatal(err)
				}
			}
			s := NewHandler(opts)
			defer s.Close()
			for _, tc := range []struct {
				method, path string
				status       int
				allow        []string
			}{
				{"HEAD", "/healthz", 200, nil},
				{"HEAD", "/api/auth/session", 200, nil},
				{"POST", "/healthz", 405, []string{"GET", "HEAD"}},
				{"DELETE", "/api/kv", 405, []string{"GET", "HEAD", "PUT"}},
				{"GET", "/api/nodes/2/start", 405, []string{"POST"}},
				{"GET", "/api/missing", 404, nil},
				{"POST", "/api/cluster/reset/", 404, nil},
				{"GET", "/healthz/", 404, nil},
				{"GET", "/HEALTHZ", 404, nil},
				{"POST", "/api/nodes/2/stop/", 404, nil},
			} {
				if withStatic && tc.path == "/HEALTHZ" {
					tc.status = 200 // An unrelated client route still uses SPA fallback.
				}
				if withStatic && tc.method == "POST" && tc.status == 404 {
					tc.status = 405 // StaticHandler only allows GET and HEAD.
				}
				w := request(s, tc.method, tc.path, "", nil, "")
				if w.Code != tc.status || w.Header().Get("Location") != "" || w.Header().Get("X-Request-ID") == "" {
					t.Fatalf("%s %s: status=%d headers=%v body=%q", tc.method, tc.path, w.Code, w.Header(), w.Body.String())
				}
				if tc.allow != nil {
					got := strings.Split(w.Header().Get("Allow"), ", ")
					slices.Sort(got)
					if !slices.Equal(got, tc.allow) {
						t.Fatalf("%s %s Allow=%v; want %v", tc.method, tc.path, got, tc.allow)
					}
				}
			}
			// Shutdown must also guard Gin's 404/405 and static fallback chains.
			s.Close()
			for _, path := range []string{"/healthz", "/about", "/api/missing"} {
				expectCode(t, request(s, "GET", path, "", nil, ""), 504, api.Timeout)
			}
			expectCode(t, request(s, "POST", "/healthz", "", nil, ""), 504, api.Timeout)
		})
	}
}

func TestGinHeadOverHTTPAndAuthorization(t *testing.T) {
	s := NewHandler(Options{Auth: auth.Config{Password: "secret", PublicOrigin: "http://demo.test", InsecureHTTP: true}})
	defer s.Close()
	server := httptest.NewServer(s)
	defer server.Close()
	for _, path := range []string{"/healthz", "/api/auth/session"} {
		response, err := server.Client().Head(server.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(response.Body)
		response.Body.Close()
		if err != nil || response.StatusCode != 200 || len(body) != 0 || response.Header.Get("Content-Type") != "application/json" {
			t.Fatalf("HEAD %s: status=%d body=%q err=%v", path, response.StatusCode, body, err)
		}
	}
	login := request(s, "POST", "/api/auth/login", `{"password":"secret"}`, nil, "http://demo.test")
	if login.Code != 200 {
		t.Fatal(login.Body)
	}
	cookie := login.Result().Cookies()[0]
	// Preserve the existing Origin requirement for authenticated HEAD requests.
	expectCode(t, request(s, "HEAD", "/api/kv", "", nil, "http://demo.test"), 401, api.Unauthorized)
	expectCode(t, request(s, "HEAD", "/api/kv", "", cookie, ""), 401, api.Unauthorized)
	if w := request(s, "HEAD", "/api/kv", "", cookie, "http://demo.test"); w.Code != 404 {
		t.Fatalf("authenticated HEAD without cluster: %d %s", w.Code, w.Body)
	}
}

func TestGinStrictLoginAndRequestLogs(t *testing.T) {
	var output bytes.Buffer
	s := NewHandler(Options{
		Auth:   auth.Config{Password: "secret", InsecureHTTP: true},
		Logger: testJSONLogger(&output),
	})
	defer s.Close()
	for _, body := range []string{
		`{"password":"secret","extra":true}`,
		`{"password":"secret"} {}`,
		"{\"password\":\"\xff\"}",
		`{"password":null}`, `{}`, `null`,
	} {
		expectCode(t, request(s, "POST", "/api/auth/login", body, nil, "http://demo.test"), 400, api.InvalidArgument)
	}
	if sessions, ips := s.auth.Counts(); sessions != 0 || ips != 0 {
		t.Fatal("invalid JSON reached login")
	}
	for _, tc := range []struct{ method, path string }{{"GET", "/healthz"}, {"POST", "/healthz"}, {"GET", "/api/missing"}} {
		output.Reset()
		w := request(s, tc.method, tc.path, "", nil, "")
		var row struct {
			RequestID string `json:"requestId"`
			Route     string `json:"route"`
			Status    int    `json:"status"`
		}
		if err := json.Unmarshal(output.Bytes(), &row); err != nil || row.RequestID != w.Header().Get("X-Request-ID") || row.Status != w.Code {
			t.Fatalf("request audit=%s err=%v", output.String(), err)
		}
		if tc.method == "GET" && tc.path == "/healthz" && row.Route != "/healthz" {
			t.Fatalf("route template=%q", row.Route)
		}
	}
}

func TestGinParameterAndBusinessMetadata(t *testing.T) {
	s, cookie, business := apiFixture(t, cluster.Config{Seed: 718})
	var output bytes.Buffer
	s.logger = testJSONLogger(&output)
	// Escaped digits remain valid node IDs; malformed IDs must not invoke controls.
	if w := request(s, "POST", "/api/nodes/%32/stop", "", cookie, "http://demo.test"); w.Code != 200 || business.State().Nodes[2].Running {
		t.Fatalf("escaped node parameter: %d %s", w.Code, w.Body)
	}
	var control struct {
		Route  string `json:"route"`
		NodeID string `json:"nodeId"`
	}
	if err := json.NewDecoder(&output).Decode(&control); err != nil || control.Route != "/api/nodes/:id/stop" || control.NodeID != "2" {
		t.Fatalf("control audit=%+v err=%v", control, err)
	}
	for _, id := range []string{"%30%32", "5", "-1", "bad"} {
		expectCode(t, request(s, "POST", "/api/nodes/"+id+"/start", "", cookie, "http://demo.test"), 400, api.InvalidArgument)
	}
	if business.State().Nodes[2].Running {
		t.Fatal("invalid node ID reached control")
	}
	output.Reset()
	w := request(s, "PUT", "/api/kv", `{"key":"metadata","value":"value","version":"0"}`, cookie, "http://demo.test")
	var response api.KVResponse
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil || w.Code != 200 {
		t.Fatalf("KV response: %d %s %v", w.Code, w.Body, err)
	}
	var audit struct {
		RequestID string `json:"requestId"`
		ClusterID string `json:"clusterId"`
	}
	if err := json.Unmarshal(output.Bytes(), &audit); err != nil || audit.RequestID != response.RequestID || audit.ClusterID != response.ClusterID || w.Header().Get("X-Request-ID") != response.RequestID {
		t.Fatalf("KV audit=%s response=%+v err=%v", output.String(), response, err)
	}
}
