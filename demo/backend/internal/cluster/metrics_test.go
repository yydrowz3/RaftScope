package cluster

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"kvserver-demo/internal/api"
	"kvserver-demo/internal/client"
	"kvserver-demo/internal/core"
	"kvserver-demo/internal/kv"
	"kvserver-demo/internal/transport"
)

func TestOperationWindow(t *testing.T) {
	now := time.Now()
	w := operationWindow{now: func() time.Time { return now }}
	check := func(completed, success float64) {
		t.Helper()
		want := api.KVMetrics{WindowSeconds: 5, CompletedQPS: completed, SuccessQPS: success}
		if got := w.snapshot(); got != want {
			t.Fatalf("got %+v; want %+v", got, want)
		}
	}
	check(0, 0)
	w.record(true)
	check(0.2, 0.2) // Startup still uses the full five-second denominator.
	now = now.Add(time.Second)
	w.record(false)
	check(0.4, 0.2)
	now = now.Add(4*time.Second - time.Nanosecond)
	check(0.4, 0.2)
	now = now.Add(time.Nanosecond)
	check(0.2, 0) // A completion exactly five seconds old is outside the window.
	now = now.Add(time.Second)
	check(0, 0) // Reading ages out idle windows without any new completion.
	if w.completions != nil {
		t.Fatal("idle window retained completion storage")
	}
	w.record(true)
	now = now.Add(6 * time.Second)
	w.record(false) // Recording also prunes expired completions.
	check(0.2, 0)
}

func TestOperationWindowConcurrent(t *testing.T) {
	now := time.Now()
	w := operationWindow{now: func() time.Time { return now }}
	var wg sync.WaitGroup
	for i := range 200 {
		wg.Go(func() {
			w.record(i%2 == 0)
			view := w.snapshot()
			if view.SuccessQPS > view.CompletedQPS {
				t.Errorf("inconsistent snapshot: %+v", view)
			}
		})
	}
	wg.Wait()
	if got := w.snapshot(); got.CompletedQPS != 40 || got.SuccessQPS != 20 {
		t.Fatal(got)
	}
}

func TestClusterMetricsCountCompletionsOnce(t *testing.T) {
	var calls atomic.Int32
	var retry atomic.Bool
	c := testCluster(t, Config{WrapTarget: func(client.Target) client.Target {
		return targetFunc(func(_ context.Context, _ core.NodeID, cmd kv.Command) (kv.Result, error) {
			calls.Add(1)
			if retry.CompareAndSwap(false, true) {
				return kv.Result{}, &transport.CallError{Delivery: transport.NotDelivered, Cause: transport.ErrUnavailable}
			}
			code := kv.OK
			switch cmd.Key {
			case "missing":
				code = kv.NoKey
			case "conflict":
				code = kv.VersionConflict
			case "capacity":
				code = kv.CapacityExceeded
			}
			return kv.Result{Code: code}, nil
		})
	}})
	now := time.Now()
	c.current.metrics.now = func() time.Time { return now }
	ctx := context.Background()
	for range 25 {
		command(t, c, kv.Command{Operation: kv.Get, Key: "ok"})
	}
	for _, key := range []string{"missing", "conflict", "capacity"} {
		c.Execute(ctx, kv.Command{Operation: kv.Get, Key: key})
	}
	state := c.State()
	if len(state.RecentOperations) != RecentLimit || state.Metrics.CompletedQPS != 5.6 || state.Metrics.SuccessQPS != 5 {
		t.Fatal(state.Metrics, len(state.RecentOperations))
	}
	if calls.Load() != 29 {
		t.Fatalf("expected one retry, got %d calls", calls.Load())
	}
	// Invalid direct requests must not enter the completion window either.
	if out := c.Execute(ctx, kv.Command{Operation: kv.Get}); out.Result.Code != kv.InvalidArgument {
		t.Fatal(out)
	}
	if c.State().Metrics != state.Metrics || calls.Load() != 29 {
		t.Fatal("invalid input changed metrics or reached the target")
	}
	if err := c.StopNode(0); err != nil {
		t.Fatal(err)
	}
	if err := c.StartNode(0); err != nil {
		t.Fatal(err)
	}
	if c.State().Metrics != state.Metrics {
		t.Fatal("node restart cleared metrics")
	}
	now = now.Add(5 * time.Second)
	if got := c.State().Metrics; got != (api.KVMetrics{WindowSeconds: 5}) {
		t.Fatal("idle metrics did not expire", got)
	}
}

func TestClusterMetricsUseCompletionTime(t *testing.T) {
	entered, release := make(chan struct{}), make(chan struct{})
	c := testCluster(t, Config{WrapTarget: func(client.Target) client.Target {
		return targetFunc(func(ctx context.Context, _ core.NodeID, _ kv.Command) (kv.Result, error) {
			close(entered)
			select {
			case <-ctx.Done():
				return kv.Result{}, ctx.Err()
			case <-release:
				return kv.Result{Code: kv.OK}, nil
			}
		})
	}})
	var elapsed atomic.Int64
	start := time.Now()
	c.current.metrics.now = func() time.Time { return start.Add(time.Duration(elapsed.Load())) }
	done := make(chan Outcome, 1)
	go func() { done <- c.Execute(context.Background(), kv.Command{Operation: kv.Get, Key: "slow"}) }()
	<-entered
	elapsed.Store(int64(6 * time.Second))
	if got := c.State().Metrics; got.CompletedQPS != 0 {
		t.Fatal("in-flight request counted", got)
	}
	close(release)
	if out := <-done; out.Result.Code != kv.OK {
		t.Fatal(out)
	}
	if got := c.State().Metrics; got.CompletedQPS != 0.2 || got.SuccessQPS != 0.2 {
		t.Fatal("completion used request start time", got)
	}
}

type heldMetricsScenario struct{ entered chan context.Context }

func (e heldMetricsScenario) Execute(ctx context.Context, _ kv.Command) Outcome {
	e.entered <- ctx
	<-ctx.Done()
	return Outcome{Result: kv.Result{Code: client.Timeout}}
}

func TestClusterMetricsIncludeScenarioDiagnostics(t *testing.T) {
	c := testCluster(t, Config{})
	executor := heldMetricsScenario{entered: make(chan context.Context, 1)}
	if _, err := c.StartScenario(api.ElectionReplication, executor); err != nil {
		t.Fatal(err)
	}
	var ctx context.Context
	select {
	case ctx = <-executor.entered:
	case <-time.After(4 * time.Second):
		t.Fatal("scenario did not reach KV execution")
	}
	if out := c.ExecuteAt(ctx, leader(t, c), kv.Command{Operation: kv.Get, Key: "missing"}); out.Result.Code != kv.NoKey {
		t.Fatal(out)
	}
	if got := c.State().Metrics; got.CompletedQPS != 0.2 || got.SuccessQPS != 0 {
		t.Fatal("scenario diagnostic not counted", got)
	}
	if out := c.ExecuteAt(context.Background(), 0, kv.Command{Operation: kv.Get, Key: "missing"}); out.Result.Code != ScenarioBusy {
		t.Fatal(out)
	}
	if out := c.Execute(context.Background(), kv.Command{Operation: kv.Get, Key: "missing"}); out.Result.Code != ScenarioBusy {
		t.Fatal(out)
	}
	if got := c.State().Metrics; got.CompletedQPS != 0.2 || got.SuccessQPS != 0 {
		t.Fatal("scenario rejection counted", got)
	}
	if _, err := c.CancelScenario(context.Background()); err != nil {
		t.Fatal(err)
	}
}
