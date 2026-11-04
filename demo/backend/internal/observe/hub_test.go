package observe

import (
	"bytes"
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"kvserver-demo/internal/api"
	"kvserver-demo/internal/cluster"
	"kvserver-demo/internal/core"
	"kvserver-demo/internal/kv"
	"kvserver-demo/internal/raft"
)

type fakeSource struct {
	mu     sync.Mutex
	state  cluster.State
	events []raft.Event
}

func (f *fakeSource) Observation() (cluster.State, []raft.Event) {
	f.mu.Lock()
	defer f.mu.Unlock()
	e := f.events
	f.events = nil
	return f.state, e
}
func fake() *fakeSource {
	f := &fakeSource{state: cluster.State{ClusterID: "first"}}
	for i := range f.state.Nodes {
		f.state.Nodes[i] = core.NodeState{ID: core.NodeID(i), InstanceID: core.InstanceID(fmt.Sprint(i)), Running: true, Role: core.Follower, KV: map[string]core.VersionedValue{}, Logs: []core.LogSummary{}}
	}
	return f
}
func TestBoundedBroadcastAndReset(t *testing.T) {
	f := fake()
	h := New(f)
	defer h.Close()
	sub, code := h.Subscribe()
	if code != "" {
		t.Fatal(code)
	}
	if packet := <-sub.C; !bytes.HasPrefix(packet, []byte("event: state\n")) || !bytes.Contains(packet, []byte(`"nodeId":0`)) {
		t.Fatal(string(packet))
	}
	for i := 0; i < 600; i++ {
		f.mu.Lock()
		f.events = append(f.events, raft.Event{NodeID: 0, Kind: raft.Committed, Index: i})
		f.mu.Unlock()
		h.Refresh()
	}
	if n, history := h.Counts(); n != 1 || history != 500 {
		t.Fatalf("connections=%d events=%d", n, history)
	}
	sub.Close() // Evicted subscriptions retain their slot until their owner exits.
	sub.Close()
	sub, _ = h.Subscribe()
	<-sub.C
	f.mu.Lock()
	f.state.ClusterID = "second"
	f.mu.Unlock()
	h.Refresh()
	packet := <-sub.C
	if !bytes.HasPrefix(packet, []byte("event: reset\n")) || bytes.Contains(packet, []byte(`"clusterId":"first"`)) {
		t.Fatal(string(packet))
	}
	if _, ok := <-sub.C; ok {
		t.Fatal("reset should retire subscription")
	}
	fresh, _ := h.Subscribe()
	defer fresh.Close()
	if !bytes.HasPrefix(<-fresh.C, []byte("event: state\n")) {
		t.Fatal("reconnect")
	}
	state := h.State()
	state.Nodes[0].KV["evil"] = api.KVValue{}
	if len(h.State().Nodes[0].KV) != 0 {
		t.Fatal("state alias")
	}
}
func TestConnections(t *testing.T) {
	h := New(fake())
	var subs []*Subscription
	defer h.Close()
	for i := 0; i < MaxConnections; i++ {
		s, code := h.Subscribe()
		if code != "" {
			t.Fatal(i, code)
		}
		subs = append(subs, s)
		for _, s := range subs {
			for len(s.queue) > 0 {
				<-s.C
			}
		}
	}
	if _, code := h.Subscribe(); code != api.RateLimited {
		t.Fatal(code)
	}
	for _, s := range subs {
		s.Close()
	}
	if n, _ := h.Counts(); n != 0 {
		t.Fatal(n)
	}
}
func TestObservationDoesNotPropose(t *testing.T) {
	c, err := cluster.New(cluster.Config{Seed: 4201})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	// Disable elections by stopping all nodes, then exercise observation repeatedly.
	for i := 0; i < core.NodeCount; i++ {
		if err := c.StopNode(core.NodeID(i)); err != nil {
			t.Fatal(err)
		}
	}
	before := c.State()
	h := New(c)
	defer h.Close()
	for i := 0; i < 30; i++ {
		h.State()
		sub, code := h.Subscribe()
		if code != "" {
			t.Fatal(code)
		}
		<-sub.C
		sub.Close()
		h.Refresh()
	}
	after := c.State()
	for i := range before.Nodes {
		if before.Nodes[i].LastLogIndex != after.Nodes[i].LastLogIndex {
			t.Fatal("observation proposed log")
		}
	}
}
func TestLiveObservationAndRecentOperations(t *testing.T) {
	c, err := cluster.New(cluster.Config{Seed: 5201})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	h := New(c)
	defer h.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	outcome := c.Execute(ctx, kv.Command{Operation: kv.Put, Key: "hello", Value: "private", Version: 0})
	if outcome.Result.Code != kv.OK {
		t.Fatal(outcome)
	}
	h.Refresh()
	state := h.State()
	if len(state.RecentOperations) != 1 || state.RecentOperations[0].Result.Version != 1 {
		t.Fatal(state.RecentOperations)
	}
	sub, _ := h.Subscribe()
	defer sub.Close()
	packet := <-sub.C
	if !bytes.Contains(packet, []byte(`"type":"log-appended"`)) || !bytes.Contains(packet, []byte(`"type":"committed"`)) || !bytes.Contains(packet, []byte(`"type":"operation-finished"`)) {
		t.Fatal(string(packet))
	}
	deadline := time.Now().Add(3 * time.Second)
	for {
		ready := true
		for _, n := range c.State().Nodes {
			if n.LastApplied < 2 {
				ready = false
			}
		}
		if ready {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("replication deadline")
		}
		time.Sleep(time.Millisecond)
	}
	before := c.State()
	for range 20 {
		h.Refresh()
		h.State()
		sub, code := h.Subscribe()
		if code != "" {
			t.Fatal(code)
		}
		<-sub.C
		sub.Close()
	}
	after := c.State()
	for i := range before.Nodes {
		if before.Nodes[i].LastLogIndex != after.Nodes[i].LastLogIndex {
			t.Fatal("live observer created proposal")
		}
	}
	if _, err := c.Reset(); err != nil {
		t.Fatal(err)
	}
	h.Refresh()
	if h.State().ClusterID == state.ClusterID || len(h.State().RecentOperations) != 0 {
		t.Fatal("reset")
	}
}
