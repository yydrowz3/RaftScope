package cluster

import (
	"context"
	"kvserver-demo/internal/client"
	"kvserver-demo/internal/core"
	"kvserver-demo/internal/kv"
	"kvserver-demo/internal/transport"
	"reflect"
	"sync/atomic"
	"testing"
	"time"
)

type targetFunc func(context.Context, core.NodeID, kv.Command) (kv.Result, error)

func (f targetFunc) Call(ctx context.Context, id core.NodeID, command kv.Command) (kv.Result, error) {
	return f(ctx, id, command)
}
func testCluster(t *testing.T, cfg Config) *Cluster {
	t.Helper()
	if cfg.Seed == 0 {
		cfg.Seed = 2026110333
	}
	t.Logf("cluster seed=%d", cfg.Seed)
	c, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if t.Failed() {
			t.Logf("state=%+v stats=%+v", c.State(), c.Stats())
		}
		c.Close()
	})
	return c
}
func until(t *testing.T, description string, fn func() bool) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	tick := time.NewTicker(3 * time.Millisecond)
	defer tick.Stop()
	for {
		if fn() {
			return
		}
		select {
		case <-ctx.Done():
			t.Fatal(description)
		case <-tick.C:
		}
	}
}
func leader(t *testing.T, c *Cluster) core.NodeID {
	t.Helper()
	var id core.NodeID
	until(t, "cluster leader", func() bool {
		for _, n := range c.State().Nodes {
			if n.Running && n.Role == core.Leader {
				id = n.ID
				return true
			}
		}
		return false
	})
	return id
}
func command(t *testing.T, c *Cluster, op kv.Command) Outcome {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	result := c.Execute(ctx, op)
	if result.Result.Code != kv.OK {
		t.Fatalf("%+v => %+v", op, result)
	}
	return result
}
func waitReplicas(t *testing.T, c *Cluster, key string, version uint64) {
	t.Helper()
	until(t, "all replicas applied version", func() bool {
		for _, n := range c.State().Nodes {
			if !n.Running || n.KV[key].Version != version {
				return false
			}
		}
		return true
	})
}
func stopFollowers(t *testing.T, c *Cluster) core.NodeID {
	t.Helper()
	id := leader(t, c)
	for other := range core.NodeCount {
		if core.NodeID(other) != id {
			if err := c.StopNode(core.NodeID(other)); err != nil {
				t.Fatal(err)
			}
		}
	}
	return id
}
func TestClusterFaultRecoveryAndObservations(t *testing.T) {
	c := testCluster(t, Config{})
	oldID := c.State().ClusterID
	put := command(t, c, kv.Command{Operation: kv.Put, Key: "key", Value: "value"})
	if put.ClusterID != oldID || put.RequestID == "" || put.Result.Version != 1 {
		t.Fatal(put)
	}
	waitReplicas(t, c, "key", 1)
	before := c.State()
	for range 30 {
		_ = c.State()
	}
	after := c.State()
	for id := range core.NodeCount {
		if before.Nodes[id].LastLogIndex != after.Nodes[id].LastLogIndex {
			t.Fatal("state collection appended logs")
		}
	}
	id := leader(t, c)
	instance := c.State().Nodes[id].InstanceID
	if err := c.StopNode(id); err != nil {
		t.Fatal(err)
	}
	if err := c.StopNode(id); err != nil {
		t.Fatal(err)
	}
	get := command(t, c, kv.Command{Operation: kv.Get, Key: "key"})
	if get.Result.Value != "value" {
		t.Fatal(get)
	}
	if err := c.StartNode(id); err != nil {
		t.Fatal(err)
	}
	if err := c.StartNode(id); err != nil {
		t.Fatal(err)
	}
	waitReplicas(t, c, "key", 1)
	if c.State().Nodes[id].InstanceID == instance {
		t.Fatal("node restart reused instance")
	}
	for other := range core.NodeCount {
		if err := c.StopNode(core.NodeID(other)); err != nil {
			t.Fatal(err)
		}
	}
	for other := range core.NodeCount {
		if err := c.StartNode(core.NodeID(other)); err != nil {
			t.Fatal(err)
		}
	}
	command(t, c, kv.Command{Operation: kv.Get, Key: "key"})
	waitReplicas(t, c, "key", 1)
	for range RecentLimit + 3 {
		command(t, c, kv.Command{Operation: kv.Get, Key: "key"})
	}
	if len(c.State().RecentOperations) != RecentLimit {
		t.Fatal("recent operations not bounded")
	}
	view := c.State()
	delete(view.Nodes[0].KV, "key")
	view.RecentOperations[0].ClusterID = "changed"
	if c.State().Nodes[0].KV["key"].Value != "value" || c.State().RecentOperations[0].ClusterID == "changed" {
		t.Fatal("state leaked aliases")
	}
}
func TestNoQuorumTimeoutAndUnknownWrite(t *testing.T) {
	c := testCluster(t, Config{Seed: 2026110334})
	leader(t, c)
	stopFollowers(t, c)
	for _, op := range []kv.Operation{kv.Get, kv.Put} {
		ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
		out := c.Execute(ctx, kv.Command{Operation: op, Key: "k"})
		cancel()
		want := client.Timeout
		if op == kv.Put {
			want = client.WriteUnknown
		}
		if out.Result.Code != want {
			t.Fatalf("no quorum %s=%+v", op, out)
		}
	}
	until(t, "cancelled waiters cleaned", func() bool {
		for _, n := range c.Stats().Nodes {
			if n.RSM.Waiters != 0 {
				return false
			}
		}
		return true
	})
	if got := c.State().Metrics; got.CompletedQPS != 0.4 || got.SuccessQPS != 0 {
		t.Fatal("timeout/unknown results must count as unsuccessful completions", got)
	}
	for id := range core.NodeCount {
		if err := c.StopNode(core.NodeID(id)); err != nil {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 80*time.Millisecond)
	defer cancel()
	if out := c.Execute(ctx, kv.Command{Operation: kv.Put, Key: "not delivered"}); out.Result.Code != client.Timeout {
		t.Fatalf("definite non-delivery became unknown: %+v", out)
	}
}
func TestResetCancelsInFlightAndSeparatesHistory(t *testing.T) {
	c := testCluster(t, Config{Seed: 2026110335})
	command(t, c, kv.Command{Operation: kv.Put, Key: "old", Value: "data"})
	stopFollowers(t, c)
	old := c.State().ClusterID
	done := make(chan Outcome, 1)
	go func() { done <- c.Execute(context.Background(), kv.Command{Operation: kv.Put, Key: "pending"}) }()
	until(t, "pending operation before reset", func() bool {
		for _, n := range c.Stats().Nodes {
			if n.RSM.Waiters != 0 {
				return true
			}
		}
		return false
	})
	next, err := c.Reset()
	if err != nil {
		t.Fatal(err)
	}
	if next == old || next != c.State().ClusterID || len(c.State().RecentOperations) != 0 || c.State().Metrics.CompletedQPS != 0 || c.State().Metrics.SuccessQPS != 0 {
		t.Fatal("reset reused state/history")
	}
	select {
	case out := <-done:
		if out.ClusterID != old || out.Result.Code != client.WriteUnknown {
			t.Fatalf("old request lost identity/uncertainty: %+v", out)
		}
	case <-time.After(time.Second):
		t.Fatal("reset did not join request")
	}
	retired := c.LastRetired()
	if retired.ActiveRequests != 0 || retired.Network.InFlight != 0 || !retired.Network.Closed {
		t.Fatal(retired)
	}
	for _, n := range retired.Nodes {
		if n.ActiveRequests != 0 || n.RSM.Waiters != 0 || n.RSM.ActiveTasks != 0 {
			t.Fatal(n)
		}
	}
	result := c.Execute(context.Background(), kv.Command{Operation: kv.Get, Key: "old"})
	if result.Result.Code != kv.NoKey {
		t.Fatal("reset retained KV")
	}
}
func TestLostAppliedPutResponseReturnsUnknownOnConflict(t *testing.T) {
	var lost atomic.Bool
	c := testCluster(t, Config{Seed: 2026110336, WrapTarget: func(inner client.Target) client.Target {
		return targetFunc(func(ctx context.Context, id core.NodeID, op kv.Command) (kv.Result, error) {
			result, err := inner.Call(ctx, id, op)
			if err == nil && op.Operation == kv.Put && result.Code == kv.OK && lost.CompareAndSwap(false, true) {
				return kv.Result{}, &transport.CallError{Delivery: transport.OutcomeUnknown, Cause: context.DeadlineExceeded}
			}
			return result, err
		})
	}})
	out := c.Execute(context.Background(), kv.Command{Operation: kv.Put, Key: "k", Value: "written"})
	if out.Result.Code != client.WriteUnknown {
		t.Fatalf("lost response became definite conflict: %+v", out)
	}
	got := command(t, c, kv.Command{Operation: kv.Get, Key: "k"})
	if got.Result.Value != "written" || got.Result.Version != 1 {
		t.Fatal(got)
	}
	conflict := c.Execute(context.Background(), kv.Command{Operation: kv.Put, Key: "k", Version: 0})
	if conflict.Result.Code != kv.VersionConflict {
		t.Fatalf("first conflict became unknown: %+v", conflict)
	}
}
func TestLateOldSuccessCannotEnterNewGenerationHistory(t *testing.T) {
	applied := make(chan struct{})
	var held atomic.Bool
	c := testCluster(t, Config{Seed: 2026110337, WrapTarget: func(inner client.Target) client.Target {
		return targetFunc(func(ctx context.Context, id core.NodeID, op kv.Command) (kv.Result, error) {
			result, err := inner.Call(ctx, id, op)
			if err == nil && op.Operation == kv.Put && result.Code == kv.OK && held.CompareAndSwap(false, true) {
				close(applied)
				<-ctx.Done()
				return result, nil
			}
			return result, err
		})
	}})
	old := c.State().ClusterID
	done := make(chan Outcome, 1)
	go func() { done <- c.Execute(context.Background(), kv.Command{Operation: kv.Put, Key: "k"}) }()
	select {
	case <-applied:
	case <-time.After(3 * time.Second):
		t.Fatal("write not applied")
	}
	if _, err := c.Reset(); err != nil {
		t.Fatal(err)
	}
	out := <-done
	if out.ClusterID != old {
		t.Fatal("late response relabelled with new ID")
	}
	if state := c.State(); state.ClusterID == old || len(state.RecentOperations) != 0 || state.Metrics.CompletedQPS != 0 || state.Metrics.SuccessQPS != 0 || !reflect.DeepEqual(state.Nodes[0].KV, map[string]core.VersionedValue{}) {
		t.Fatal("late response polluted new generation")
	}
}

func TestFiveNodesServeWithTwoStopped(t *testing.T) {
	c := testCluster(t, Config{Seed: 2026110360})
	command(t, c, kv.Command{Operation: kv.Put, Key: "quorum", Value: "before"})
	waitReplicas(t, c, "quorum", 1)
	old := leader(t, c)
	stopped := []core.NodeID{old, (old + 1) % core.NodeCount}
	for _, id := range stopped {
		if err := c.StopNode(id); err != nil {
			t.Fatal(err)
		}
	}
	command(t, c, kv.Command{Operation: kv.Put, Key: "quorum", Value: "three nodes", Version: 1})
	read := command(t, c, kv.Command{Operation: kv.Get, Key: "quorum"})
	if read.Result.Value != "three nodes" || read.Result.Version != 2 {
		t.Fatal(read)
	}
	for _, id := range stopped {
		if err := c.StartNode(id); err != nil {
			t.Fatal(err)
		}
	}
	waitReplicas(t, c, "quorum", 2)
	// Leave the current leader with one follower: neither formal reads nor writes can finish.
	current := leader(t, c)
	remaining := (current + 1) % core.NodeCount
	for id := range core.NodeCount {
		if core.NodeID(id) != current && core.NodeID(id) != remaining {
			if err := c.StopNode(core.NodeID(id)); err != nil {
				t.Fatal(err)
			}
		}
	}
	for _, op := range []kv.Operation{kv.Get, kv.Put} {
		ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
		result := c.Execute(ctx, kv.Command{Operation: op, Key: "quorum", Value: "unconfirmed", Version: 2})
		cancel()
		want := client.Timeout
		if op == kv.Put {
			want = client.WriteUnknown
		}
		if result.Result.Code != want {
			t.Fatalf("two survivors returned %+v; want %s", result, want)
		}
	}
	for _, n := range c.State().Nodes {
		if n.KV["quorum"].Version != 2 {
			t.Fatal("minority write applied")
		}
	}
}
