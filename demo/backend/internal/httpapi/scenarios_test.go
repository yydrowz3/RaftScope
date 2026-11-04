package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"kvserver-demo/internal/api"
	"kvserver-demo/internal/cluster"
	"kvserver-demo/internal/kv"
)

type heldScenario struct{ entered chan struct{} }

func (e heldScenario) Execute(ctx context.Context, cmd kv.Command) cluster.Outcome {
	select {
	case e.entered <- struct{}{}:
	default:
	}
	<-ctx.Done()
	return cluster.Outcome{Result: kv.Result{Code: "TIMEOUT"}}
}
func TestScenarioHTTPAuthorizationAndOwnership(t *testing.T) {
	s, cookie, c := apiFixture(t, cluster.Config{Seed: 2026110405})
	expectCode(t, request(s, http.MethodPost, "/api/scenarios", `{"id":"election-replication"}`, nil, "http://demo.test"), 401, api.Unauthorized)
	expectCode(t, request(s, http.MethodDelete, "/api/scenarios/current", "", nil, "http://demo.test"), 401, api.Unauthorized)
	expectCode(t, request(s, http.MethodPost, "/api/scenarios", `{"id":"invalid"}`, cookie, "http://demo.test"), 400, api.InvalidArgument)
	for _, body := range []string{`{}`, `null`, `{"id":null}`, `{"id":"election-replication","extra":1}`} {
		expectCode(t, request(s, "POST", "/api/scenarios", body, cookie, "http://demo.test"), 400, api.InvalidArgument)
	}
	w := request(s, "POST", "/api/scenarios", `{"id":"election-replication"}`, cookie, "http://demo.test")
	var started api.ScenarioState
	json.Unmarshal(w.Body.Bytes(), &started)
	if w.Code != 200 || started.RunID == nil {
		t.Fatal(w.Body)
	}
	w = request(s, "DELETE", "/api/scenarios/current", "", cookie, "http://demo.test")
	if w.Code != 200 {
		t.Fatal(w.Body)
	}
	// Hold a real run at the first write to deterministically exercise contention.
	held := heldScenario{make(chan struct{}, 1)}
	if _, err := c.StartScenario(api.ElectionReplication, held); err != nil {
		t.Fatal(err)
	}
	select {
	case <-held.entered:
	case <-time.After(3 * time.Second):
		t.Fatal("run did not reach write")
	}
	expectCode(t, request(s, "POST", "/api/scenarios", `{"id":"leader-failover"}`, cookie, "http://demo.test"), 409, api.ScenarioBusy)
	expectCode(t, request(s, "GET", "/api/kv?key=x", "", cookie, ""), 409, api.ScenarioBusy)
	expectCode(t, request(s, "PUT", "/api/kv", `{"key":"x","value":"v","version":"0"}`, cookie, "http://demo.test"), 409, api.ScenarioBusy)
	expectCode(t, request(s, "POST", "/api/nodes/0/stop", "", cookie, "http://demo.test"), 409, api.ScenarioBusy)
	matrix, err := json.Marshal(api.NetworkRequest{Links: api.NetworkMatrix(c.State().Network.Links)})
	if err != nil {
		t.Fatal(err)
	}
	expectCode(t, request(s, "PUT", "/api/network", string(matrix), cookie, "http://demo.test"), 409, api.ScenarioBusy)
	before := c.State().ClusterID
	w = request(s, "POST", "/api/cluster/reset", "", cookie, "http://demo.test")
	if w.Code != 200 || before == c.State().ClusterID || c.Scenario().Status != api.ScenarioIdle {
		t.Fatal(w.Body)
	}
}

func TestLogoutKeepsScenarioRunningAndShutdownCancelsIt(t *testing.T) {
	s, cookie, c := apiFixture(t, cluster.Config{Seed: 2026110410})
	held := heldScenario{make(chan struct{}, 1)}
	if _, err := c.StartScenario(api.ElectionReplication, held); err != nil {
		t.Fatal(err)
	}
	select {
	case <-held.entered:
	case <-time.After(3 * time.Second):
		t.Fatal("run did not reach write")
	}
	if w := request(s, "POST", "/api/auth/logout", "", cookie, "http://demo.test"); w.Code != 200 {
		t.Fatal(w.Body)
	}
	if c.Scenario().Status != api.ScenarioRunning {
		t.Fatal("logout cancelled scenario")
	}
	s.observer.Refresh()
	w := request(s, "GET", "/api/state", "", nil, "")
	var state api.ClusterState
	json.Unmarshal(w.Body.Bytes(), &state)
	if w.Code != 200 || state.Scenario.Status != api.ScenarioRunning {
		t.Fatal(w.Body)
	}
	expectCode(t, request(s, "DELETE", "/api/scenarios/current", "", cookie, "http://demo.test"), 401, api.Unauthorized)
	s.Close()
	if c.Scenario().Status != api.ScenarioCancelled || c.Stats().ScenarioTasks != 0 {
		t.Fatal("shutdown left runner alive")
	}
}
