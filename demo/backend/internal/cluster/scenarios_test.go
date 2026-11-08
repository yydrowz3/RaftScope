package cluster_test

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"kvserver-demo/internal/admission"
	"kvserver-demo/internal/api"
	"kvserver-demo/internal/cluster"
	"kvserver-demo/internal/core"
	"kvserver-demo/internal/kv"
	"kvserver-demo/internal/observe"
)

func scenarioCluster(t *testing.T, cfg cluster.Config) (*cluster.Cluster, *admission.Executor) {
	t.Helper()
	c, err := cluster.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	return c, admission.NewExecutor(c, nil)
}
func await(t *testing.T, limit time.Duration, condition func() bool) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	for !condition() {
		select {
		case <-ctx.Done():
			t.Fatal("condition deadline")
		case <-ticker.C:
		}
	}
}
func terminal(s api.ScenarioState) bool {
	return s.Status == api.ScenarioCompleted || s.Status == api.ScenarioFailed || s.Status == api.ScenarioCancelled
}
func TestElectionAndFailoverScenarios(t *testing.T) {
	for _, id := range []api.ScenarioID{api.ElectionReplication, api.LeaderFailover} {
		t.Run(string(id), func(t *testing.T) {
			c, e := scenarioCluster(t, cluster.Config{Seed: 2026110401})
			h := observe.New(c)
			defer h.Close()
			before := c.State().ClusterID
			started, err := c.StartScenario(id, e)
			if err != nil || started.RunID == nil || started.Status != api.ScenarioRunning {
				t.Fatal(started, err)
			}
			if c.State().ClusterID == before || *started.RunID == c.State().ClusterID {
				t.Fatal("run/cluster identity")
			}
			await(t, 12*time.Second, func() bool { return terminal(c.Scenario()) })
			result := c.Scenario()
			if result.Status != api.ScenarioCompleted || result.Progress != 1 || result.StepIndex != result.TotalSteps {
				t.Fatal(result)
			}
			if result.StepMessage == nil || result.StepMessage.Key != "backend.step.completed" {
				t.Fatal("missing completed message", result)
			}
			if got := c.State().Metrics; got.WindowSeconds != 5 || got.CompletedQPS == 0 || got.SuccessQPS == 0 {
				t.Fatal("scenario completions missing from metrics", got)
			}
			key, version, value := "demo-election", uint64(1), "Raft 达成共识"
			if id == api.LeaderFailover {
				key, version, value = "demo-failover", 2, "故障后"
			}
			for _, n := range c.State().Nodes {
				entry := n.KV[key]
				if !n.Running || entry.Version != version || entry.Value != value {
					t.Fatal(n)
				}
			}
			h.Refresh()
			sub, code := h.Subscribe()
			if code != "" {
				t.Fatal(code)
			}
			defer sub.Close()
			packet := <-sub.C
			if !bytes.Contains(packet, []byte(`"type":"scenario-step"`)) || !bytes.Contains(packet, []byte(`"type":"scenario-finished"`)) || !bytes.Contains(packet, []byte(`"key":"backend.event.scenario-finished"`)) {
				t.Fatal(string(packet))
			}
			if c.Stats().ScenarioTasks != 0 || e.Active() != 0 {
				t.Fatal("runner tasks leaked")
			}
		})
	}
}

type pausedExecutor struct {
	inner   *admission.Executor
	entered chan struct{}
}

func (e pausedExecutor) Execute(ctx context.Context, command kv.Command) cluster.Outcome {
	select {
	case e.entered <- struct{}{}:
	default:
	}
	<-ctx.Done()
	return e.inner.Execute(ctx, command)
}
func TestScenarioOwnershipCancelAndReset(t *testing.T) {
	c, e := scenarioCluster(t, cluster.Config{Seed: 2026110402})
	held := pausedExecutor{e, make(chan struct{}, 1)}
	run, err := c.StartScenario(api.ElectionReplication, held)
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-held.entered:
	case <-time.After(3 * time.Second):
		t.Fatal("did not reach write")
	}
	if _, err := c.StartScenario(api.LeaderFailover, e); !errors.Is(err, cluster.ErrScenarioBusy) {
		t.Fatal(err)
	}
	if out := e.Execute(context.Background(), kv.Command{Operation: kv.Get, Key: "x"}); out.Result.Code != cluster.ScenarioBusy {
		t.Fatal(out)
	}
	if got := c.State().Metrics; got.CompletedQPS != 0 || got.SuccessQPS != 0 {
		t.Fatal("scenario ownership rejection counted as a completion", got)
	}
	if err := c.StopNode(0); !errors.Is(err, cluster.ErrScenarioBusy) {
		t.Fatal(err)
	}
	if err := c.StartNode(0); !errors.Is(err, cluster.ErrScenarioBusy) {
		t.Fatal(err)
	}
	if err := c.SetLinks(c.State().Network.Links); !errors.Is(err, cluster.ErrScenarioBusy) {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	state, err := c.CancelScenario(ctx)
	if err != nil || state.Status != api.ScenarioCancelled {
		t.Fatal(state, err)
	}
	if state.ReasonMessage == nil || state.ReasonMessage.Key != "backend.reason.cancelled" {
		t.Fatal("missing cancellation message", state)
	}
	if c.Stats().ScenarioTasks != 0 || e.Active() != 0 {
		t.Fatal("cancel leaked work")
	}
	if _, err := c.StartScenario(api.ElectionReplication, held); err != nil {
		t.Fatal(err)
	}
	old := c.State().ClusterID
	next, err := c.Reset()
	if err != nil || next == old || c.Scenario().Status != api.ScenarioIdle {
		t.Fatal(next, err, c.Scenario())
	}
	if c.Stats().ScenarioTasks != 0 {
		t.Fatal("reset leaked runner")
	}
	if state := c.Scenario(); state.RunID != nil && *state.RunID == *run.RunID {
		t.Fatal("old run published after reset")
	}
	if err := c.StopNode(core.NodeID(2)); err != nil {
		t.Fatal("manual control did not recover", err)
	}
}
func TestStepTimeoutAndSharedAdmission(t *testing.T) {
	c, e := scenarioCluster(t, cluster.Config{Seed: 2026110403, StepTimeout: time.Millisecond})
	if _, err := c.StartScenario(api.ElectionReplication, e); err != nil {
		t.Fatal(err)
	}
	await(t, time.Second, func() bool { return terminal(c.Scenario()) })
	if s := c.Scenario(); s.Status != api.ScenarioFailed || s.Reason == nil || !strings.Contains(*s.Reason, "步骤超时") {
		t.Fatal(s)
	}
	failed := c.Scenario()
	if failed.ReasonMessage == nil || failed.ReasonMessage.Key != "backend.reason.step-timeout" || failed.ReasonMessage.Params["stepKey"] != "backend.step.elect-leader" {
		t.Fatal("missing timeout details", failed)
	}
	failed.ReasonMessage.Params["stepKey"] = "mutated"
	if c.Scenario().ReasonMessage.Params["stepKey"] != "backend.step.elect-leader" {
		t.Fatal("scenario message params alias")
	}
	// Exhaust one frozen shared budget. The scenario must not bypass it or propose a write.
	c2, _ := scenarioCluster(t, cluster.Config{Seed: 2026110404, StepTimeout: time.Second})
	now := time.Now()
	gate := admission.New(func() time.Time { return now })
	for range admission.Burst {
		release, code := gate.Acquire(context.Background())
		if code != kv.OK {
			t.Fatal(code)
		}
		release()
	}
	shared := admission.NewExecutor(c2, gate)
	if _, err := c2.StartScenario(api.ElectionReplication, shared); err != nil {
		t.Fatal(err)
	}
	await(t, 4*time.Second, func() bool { return terminal(c2.Scenario()) })
	if s := c2.Scenario(); s.Status != api.ScenarioFailed || s.StepIndex != 2 {
		t.Fatal(s)
	}
	for _, n := range c2.State().Nodes {
		if len(n.KV) != 0 {
			t.Fatal("scenario bypassed admission")
		}
	}
}

func TestFaultScenariosRepeated(t *testing.T) {
	for _, id := range []api.ScenarioID{api.NetworkPartition, api.SnapshotCatchup} {
		t.Run(string(id), func(t *testing.T) {
			c, e := scenarioCluster(t, cluster.Config{Seed: 2026110406})
			for repeat := 0; repeat < 3; repeat++ {
				if _, err := c.StartScenario(id, e); err != nil {
					t.Fatal(repeat, err)
				}
				await(t, 65*time.Second, func() bool { return terminal(c.Scenario()) })
				state := c.Scenario()
				if state.Status != api.ScenarioCompleted || state.Progress != 1 || state.StepIndex != state.TotalSteps {
					t.Fatalf("repeat %d: %+v reason=%v", repeat, state, state.Reason)
				}
				if id == api.SnapshotCatchup {
					installed := uint64(0)
					for _, n := range c.Stats().Nodes {
						installed += n.RSM.SnapshotsInstalled
					}
					if installed == 0 {
						t.Fatal("did not observe InstallSnapshot")
					}
					for _, n := range c.State().Nodes {
						v := n.KV["demo-snapshot"]
						if !n.Running || v.Value != "快照后的新写入" || v.Version < 25 {
							t.Fatal("invalid snapshot recovery", n)
						}
					}
				} else {
					for _, n := range c.State().Nodes {
						if n.KV["demo-partition"].Version != 2 || n.KV["demo-partition"].Value != "多数派继续服务" {
							t.Fatal(n)
						}
					}
				}
				if c.Stats().ScenarioTasks != 0 || e.Active() != 0 {
					t.Fatal("scenario leaked work")
				}
			}
		})
	}
}
func TestFaultScenarioCancellationRestoresControls(t *testing.T) {
	for _, id := range []api.ScenarioID{api.NetworkPartition, api.SnapshotCatchup} {
		t.Run(string(id), func(t *testing.T) {
			c, e := scenarioCluster(t, cluster.Config{Seed: 2026110407})
			if _, err := c.StartScenario(id, e); err != nil {
				t.Fatal(err)
			}
			await(t, 5*time.Second, func() bool {
				state := c.State()
				if id == api.NetworkPartition {
					return !state.Network.Links[0][1] || !state.Network.Links[0][2] || !state.Network.Links[1][2]
				}
				for _, n := range state.Nodes {
					if !n.Running {
						return true
					}
				}
				return false
			})
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			if state, err := c.CancelScenario(ctx); err != nil || state.Status != api.ScenarioCancelled {
				t.Fatal(state, err)
			}
			state := c.State()
			for _, row := range state.Network.Links {
				for _, connected := range row {
					if !connected {
						t.Fatal("network not restored")
					}
				}
			}
			for _, n := range state.Nodes {
				if !n.Running {
					t.Fatal("node not restored")
				}
			}
			if err := c.StopNode(2); err != nil {
				t.Fatal("manual control not released", err)
			}
		})
	}
}

type capturingExecutor struct {
	inner    *admission.Executor
	contexts chan context.Context
}

func (e capturingExecutor) Execute(ctx context.Context, cmd kv.Command) cluster.Outcome {
	select {
	case e.contexts <- ctx:
	default:
	}
	return e.inner.Execute(ctx, cmd)
}
func (e capturingExecutor) Diagnose(ctx context.Context, id core.NodeID, cmd kv.Command) cluster.Outcome {
	return e.inner.Diagnose(ctx, id, cmd)
}
func faultVisible(c *cluster.Cluster, id api.ScenarioID) bool {
	s := c.State()
	if id == api.NetworkPartition {
		return !s.Network.Links[0][1] || !s.Network.Links[0][2] || !s.Network.Links[1][2]
	}
	for _, n := range s.Nodes {
		if !n.Running {
			return true
		}
	}
	return false
}
func assertRestored(t *testing.T, c *cluster.Cluster) {
	t.Helper()
	s := c.State()
	for _, n := range s.Nodes {
		if !n.Running {
			t.Fatal("stopped node remained", n)
		}
	}
	for _, row := range s.Network.Links {
		for _, link := range row {
			if !link {
				t.Fatal("partition remained")
			}
		}
	}
	if err := c.SetLinks(s.Network.Links); err != nil {
		t.Fatal("manual controls blocked", err)
	}
}
func TestResetDuringEveryFaultRejectsOldRunner(t *testing.T) {
	for _, id := range []api.ScenarioID{api.LeaderFailover, api.NetworkPartition, api.SnapshotCatchup} {
		t.Run(string(id), func(t *testing.T) {
			c, e := scenarioCluster(t, cluster.Config{Seed: 2026110408})
			captured := capturingExecutor{e, make(chan context.Context, 1)}
			if _, err := c.StartScenario(id, captured); err != nil {
				t.Fatal(err)
			}
			await(t, 4*time.Second, func() bool { return faultVisible(c, id) })
			// Ensure at least one request context has been captured, including the snapshot writer.
			var old context.Context
			select {
			case old = <-captured.contexts:
			case <-time.After(3 * time.Second):
				t.Fatal("no captured request")
			}
			before := c.State().ClusterID
			next, err := c.Reset()
			if err != nil || next == before {
				t.Fatal(next, err)
			}
			out := e.Execute(old, kv.Command{Operation: kv.Put, Key: "old-run", Value: "must not publish", Version: 0})
			if out.Result.Code != kv.Code("TIMEOUT") {
				t.Fatal(out)
			}
			assertRestored(t, c)
			if c.Scenario().Status != api.ScenarioIdle || c.Stats().ScenarioTasks != 0 {
				t.Fatal("old runner remains")
			}
			state, events := c.Observation()
			_ = events
			if len(state.ScenarioEvents) != 0 || len(state.RecentOperations) != 0 {
				t.Fatal("old run polluted new history")
			}
			for _, n := range state.Nodes {
				if len(n.KV) != 0 {
					t.Fatal("old run polluted new state")
				}
			}
		})
	}
}
func TestTimeoutDuringFaultsRestoresManualOperations(t *testing.T) {
	for _, id := range []api.ScenarioID{api.LeaderFailover, api.NetworkPartition, api.SnapshotCatchup} {
		t.Run(string(id), func(t *testing.T) {
			c, e := scenarioCluster(t, cluster.Config{Seed: 2026110409, StepTimeout: 900 * time.Millisecond})
			var executor cluster.ScenarioExecutor = e
			if id == api.LeaderFailover {
				executor = &blockSecondWrite{inner: e}
			}
			if _, err := c.StartScenario(id, executor); err != nil {
				t.Fatal(err)
			}
			await(t, 3*time.Second, func() bool { return faultVisible(c, id) })
			await(t, 5*time.Second, func() bool { return terminal(c.Scenario()) })
			state := c.Scenario()
			if state.Status != api.ScenarioFailed || state.Reason == nil || !strings.Contains(*state.Reason, "步骤超时") {
				t.Fatal(state)
			}
			assertRestored(t, c)
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			await(t, 3*time.Second, func() bool {
				out := e.Execute(ctx, kv.Command{Operation: kv.Get, Key: "after-timeout"})
				if out.Result.Code == kv.NoKey {
					return true
				}
				if out.Result.Code != admission.RateLimited {
					t.Fatal("formal reads did not recover", out)
				}
				return false
			})
		})
	}
}

type blockSecondWrite struct {
	inner  *admission.Executor
	writes int
}

func (e *blockSecondWrite) Execute(ctx context.Context, cmd kv.Command) cluster.Outcome {
	if cmd.Operation == kv.Put {
		e.writes++
		if e.writes == 2 {
			<-ctx.Done()
			return cluster.Outcome{Result: kv.Result{Code: "TIMEOUT"}}
		}
	}
	return e.inner.Execute(ctx, cmd)
}
