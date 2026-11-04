package node

import (
	"context"
	"errors"
	"kvserver-demo/internal/core"
	"kvserver-demo/internal/kv"
	"kvserver-demo/internal/raft"
	"kvserver-demo/internal/rsm"
	"kvserver-demo/internal/storage"
	"kvserver-demo/internal/transport"
	"math/rand"
	"sync"
	"testing"
	"time"
)

func wait(t *testing.T, description string, condition func() bool) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	tick := time.NewTicker(2 * time.Millisecond)
	defer tick.Stop()
	for {
		if condition() {
			return
		}
		select {
		case <-ctx.Done():
			t.Fatal(description)
		case <-tick.C:
		}
	}
}
func nodes(t *testing.T) (*transport.Network, [core.NodeCount]*Node, [core.NodeCount]*storage.Memory) {
	t.Helper()
	t.Log("node fixture seed=2026110301")
	net := transport.New()
	var nodes [core.NodeCount]*Node
	var stores [core.NodeCount]*storage.Memory
	for id := range nodes {
		stores[id] = storage.New()
		n, err := New(Config{ID: core.NodeID(id), Storage: stores[id], Network: net, Random: rand.New(rand.NewSource(2026110301 + int64(id)*1009))})
		if err != nil {
			t.Fatal(err)
		}
		nodes[id] = n
	}
	t.Cleanup(func() {
		for _, n := range nodes {
			n.Stop()
		}
		net.Close()
	})
	return net, nodes, stores
}
func leader(t *testing.T, nodes [core.NodeCount]*Node) int {
	t.Helper()
	index := -1
	wait(t, "node leader election", func() bool {
		for id, n := range nodes {
			if state := n.State(); state.Running && state.Role == core.Leader {
				index = id
				return true
			}
		}
		return false
	})
	return index
}
func TestNodeLifecycleAndFormalReads(t *testing.T) {
	net, all, stores := nodes(t)
	id := leader(t, all)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	put, err := all[id].Submit(ctx, kv.Command{Operation: kv.Put, Key: "key", Value: "value"})
	if err != nil || put.Code != kv.OK {
		t.Fatalf("put=%+v %v", put, err)
	}
	before := all[id].State().LastLogIndex
	for range 20 {
		_ = all[id].State()
	}
	if all[id].State().LastLogIndex != before {
		t.Fatal("debug observation submitted logs")
	}
	get, err := all[id].Submit(ctx, kv.Command{Operation: kv.Get, Key: "key"})
	if err != nil || get.Value != "value" || all[id].State().LastLogIndex <= before {
		t.Fatalf("formal Get did not use consensus: %+v %v", get, err)
	}
	oldID := all[id].InstanceID()
	var wg sync.WaitGroup
	for range 4 {
		wg.Add(1)
		go func() { defer wg.Done(); all[id].Stop() }()
	}
	wg.Wait()
	if _, err := all[id].Submit(ctx, kv.Command{Operation: kv.Get, Key: "key"}); !errors.Is(err, ErrStopped) || rsm.MayHaveExecuted(err) {
		t.Fatalf("stopped node accepted: %v", err)
	}
	n, err := New(Config{ID: core.NodeID(id), Storage: stores[id], Network: net, Random: rand.New(rand.NewSource(2026111301))})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(n.Stop)
	if n.InstanceID() == oldID {
		t.Fatal("reused instance ID")
	}
	wait(t, "restarted node restores applied KV", func() bool { return n.State().KV["key"].Value == "value" })
}
func TestNodeStopReleasesAcceptedRequest(t *testing.T) {
	net, all, _ := nodes(t)
	id := leader(t, all)
	links := net.Snapshot().Links
	for other := range links {
		if other != id {
			links[id][other], links[other][id] = false, false
		}
	}
	if err := net.SetLinks(links); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := all[id].Submit(context.Background(), kv.Command{Operation: kv.Put, Key: "pending"})
		done <- err
	}()
	wait(t, "accepted pending request", func() bool { return all[id].Stats().RSM.Waiters == 1 })
	all[id].Stop()
	select {
	case err := <-done:
		if err == nil || !rsm.MayHaveExecuted(err) {
			t.Fatalf("pending result=%v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("Stop left request blocked")
	}
	if stats := all[id].Stats(); stats.ActiveRequests != 0 || stats.RSM.Waiters != 0 || stats.RSM.ActiveTasks != 0 {
		t.Fatal(stats)
	}
	if _, err := all[(id+1)%core.NodeCount].Submit(context.Background(), kv.Command{Operation: kv.Get, Key: "k"}); err == nil || !errors.Is(err, raft.ErrNotLeader) {
		t.Fatalf("follower served local Get: %v", err)
	}
}
