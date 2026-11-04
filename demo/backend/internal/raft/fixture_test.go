package raft

import (
	"context"
	"fmt"
	"math/rand"
	"testing"
	"time"

	"kvserver-demo/internal/core"
	"kvserver-demo/internal/storage"
	"kvserver-demo/internal/transport"
)

type cluster struct {
	t         *testing.T
	net       *transport.Network
	nodes     [NodeCount]*Raft
	endpoints [NodeCount]*transport.Endpoint
	stores    [NodeCount]*storage.Memory
	apply     [NodeCount]chan core.ApplyMsg
	seed      int64
}

func newCluster(t *testing.T, seed int64) *cluster {
	t.Helper()
	t.Logf("raft seed=%d", seed)
	c := &cluster{t: t, net: transport.New(), seed: seed}
	t.Cleanup(func() {
		if t.Failed() {
			t.Log(c.diagnostics())
		}
		for _, r := range c.nodes {
			if r != nil {
				r.Stop()
			}
		}
		for _, e := range c.endpoints {
			if e != nil {
				e.Unregister()
			}
		}
		c.net.Close()
	})
	for id := range NodeCount {
		c.stores[id] = storage.New()
		c.prepare(id)
	}
	for id := range NodeCount {
		c.run(id)
	}
	return c
}

func (c *cluster) prepare(id int) {
	c.t.Helper()
	c.apply[id] = make(chan core.ApplyMsg)
	r, err := New(Config{ID: core.NodeID(id), Storage: c.stores[id], ApplyCh: c.apply[id], Random: rand.New(rand.NewSource(c.seed + int64(id)*1009))})
	if err != nil {
		c.t.Fatal(err)
	}
	e, err := c.net.Register(core.NodeID(id), r)
	if err != nil {
		r.Stop()
		c.t.Fatal(err)
	}
	c.nodes[id], c.endpoints[id] = r, e
}
func (c *cluster) run(id int) {
	c.t.Helper()
	var peers [NodeCount]core.Peer
	for to := range NodeCount {
		p, err := c.endpoints[id].Peer(core.NodeID(to))
		if err != nil {
			c.t.Fatal(err)
		}
		peers[to] = p
	}
	if err := c.nodes[id].Run(peers, c.endpoints[id].InstanceID()); err != nil {
		c.t.Fatal(err)
	}
}
func (c *cluster) stop(id int)    { c.nodes[id].Stop(); c.endpoints[id].Unregister() }
func (c *cluster) restart(id int) { c.prepare(id); c.run(id) }
func (c *cluster) isolate(id int) {
	links := c.net.Snapshot().Links
	for to := range NodeCount {
		if to != id {
			links[id][to], links[to][id] = false, false
		}
	}
	if err := c.net.SetLinks(links); err != nil {
		c.t.Fatal(err)
	}
}
func (c *cluster) heal() {
	var links transport.Matrix
	for i := range links {
		for j := range links[i] {
			links[i][j] = true
		}
	}
	if err := c.net.SetLinks(links); err != nil {
		c.t.Fatal(err)
	}
}
func (c *cluster) diagnostics() string {
	text := fmt.Sprintf("seed=%d network=%+v", c.seed, c.net.Snapshot())
	for id, r := range c.nodes {
		if r == nil {
			continue
		}
		s := r.State()
		text += fmt.Sprintf("\nnode=%d running=%v role=%s term=%d log=%d..%d commit=%d applied=%d snapshot=%d/%d error=%v", id, s.Running, s.Role, s.Term, s.FirstLogIndex, s.LastLogIndex, s.CommitIndex, s.LastApplied, s.SnapshotIndex, s.SnapshotTerm, r.Err())
	}
	return text
}
func waitFor(t *testing.T, timeout time.Duration, description string, condition func() bool) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	tick := time.NewTicker(5 * time.Millisecond)
	defer tick.Stop()
	for {
		if condition() {
			return
		}
		select {
		case <-ctx.Done():
			t.Fatalf("deadline: %s", description)
		case <-tick.C:
		}
	}
}
func observe(t *testing.T, duration time.Duration, description string, condition func() bool) {
	t.Helper()
	timer := time.NewTimer(duration)
	defer timer.Stop()
	tick := time.NewTicker(5 * time.Millisecond)
	defer tick.Stop()
	for {
		if !condition() {
			t.Fatal(description)
		}
		select {
		case <-timer.C:
			return
		case <-tick.C:
		}
	}
}
func (c *cluster) leader(exclude ...int) int {
	c.t.Helper()
	leader := -1
	waitFor(c.t, 4*time.Second, "one leader in eligible nodes", func() bool {
		leader = -1
		for id, r := range c.nodes {
			skip := false
			for _, x := range exclude {
				if id == x {
					skip = true
				}
			}
			if skip {
				continue
			}
			if _, yes := r.GetState(); yes {
				if leader != -1 {
					return false
				}
				leader = id
			}
		}
		return leader >= 0
	})
	return leader
}
