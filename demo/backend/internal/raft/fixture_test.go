package raft

import (
	"context"
	"errors"
	"fmt"
	"math/rand"
	"sync"
	"testing"
	"time"

	"kvserver-demo/internal/core"
	"kvserver-demo/internal/storage"
	"kvserver-demo/internal/transport"
)

type cluster struct {
	t             *testing.T
	net           *transport.Network
	nodes         [core.NodeCount]*Raft
	endpoints     [core.NodeCount]*transport.Endpoint
	stores        [core.NodeCount]*storage.Memory
	apply         [core.NodeCount]chan core.ApplyMsg
	seed          int64
	mu            sync.Mutex
	history       [core.NodeCount]map[int]core.ApplyMsg
	collectCancel [core.NodeCount]context.CancelFunc
	collectWG     sync.WaitGroup
	transform     func(from, to int, p core.Peer) core.Peer
	generations   [core.NodeCount]int
}

func newCluster(t *testing.T, seed int64) *cluster { return newClusterWithPeers(t, seed, nil) }
func newClusterWithPeers(t *testing.T, seed int64, transform func(from, to int, p core.Peer) core.Peer) *cluster {
	t.Helper()
	t.Logf("raft seed=%d", seed)
	c := &cluster{t: t, net: transport.New(), seed: seed, transform: transform}
	t.Cleanup(func() {
		if t.Failed() {
			t.Log(c.diagnostics())
		}
		for _, r := range c.nodes {
			if r != nil {
				r.Stop()
			}
		}
		for _, cancel := range c.collectCancel {
			if cancel != nil {
				cancel()
			}
		}
		c.collectWG.Wait()
		for _, e := range c.endpoints {
			if e != nil {
				e.Unregister()
			}
		}
		c.net.Close()
	})
	for id := range core.NodeCount {
		c.stores[id] = storage.New()
		c.prepare(id)
	}
	for id := range core.NodeCount {
		c.run(id)
	}
	return c
}

func (c *cluster) prepare(id int) {
	c.t.Helper()
	c.generations[id]++
	c.t.Logf("node=%d generation=%d seed=%d", id, c.generations[id], c.seed+int64(id)*1009+int64(c.generations[id]-1)*100003)
	c.apply[id] = make(chan core.ApplyMsg)
	r, err := New(Config{ID: core.NodeID(id), Storage: c.stores[id], ApplyCh: c.apply[id], Random: rand.New(rand.NewSource(c.seed + int64(id)*1009 + int64(c.generations[id]-1)*100003))})
	if err != nil {
		c.t.Fatal(err)
	}
	e, err := c.net.Register(core.NodeID(id), r)
	if err != nil {
		r.Stop()
		c.t.Fatal(err)
	}
	c.nodes[id], c.endpoints[id] = r, e
	ctx, cancel := context.WithCancel(context.Background())
	c.collectCancel[id] = cancel
	ch := c.apply[id]
	c.mu.Lock()
	if c.history[id] == nil {
		c.history[id] = make(map[int]core.ApplyMsg)
	}
	c.mu.Unlock()
	c.collectWG.Add(1)
	go func() {
		defer c.collectWG.Done()
		tick := time.NewTicker(2 * time.Millisecond)
		defer tick.Stop()
		previous := r.InitialSnapshot().Index
		for {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
				state := r.State()
				if state.CommitIndex < previous || state.LastApplied > state.CommitIndex {
					c.t.Errorf("node %d non-monotonic commit/application: previous=%d state=%+v", id, previous, state)
					return
				}
				previous = state.CommitIndex
			}
		}
	}()
	c.collectWG.Add(1)
	go func() {
		defer c.collectWG.Done()
		for {
			select {
			case <-ctx.Done():
				return
			case msg := <-ch:
				index := msg.CommandIndex
				if msg.SnapshotValid {
					index = msg.SnapshotIndex
				}
				if err := r.AckApplied(index); err != nil {
					if !errors.Is(err, ErrStopped) {
						c.t.Errorf("ack node %d index %d: %v", id, index, err)
					}
					continue
				}
				c.mu.Lock()
				c.history[id][index] = msg
				c.mu.Unlock()
			}
		}
	}()

}
func (c *cluster) run(id int) {
	c.t.Helper()
	var peers [core.NodeCount]core.Peer
	for to := range core.NodeCount {
		p, err := c.endpoints[id].Peer(core.NodeID(to))
		if err != nil {
			c.t.Fatal(err)
		}
		if c.transform != nil {
			p = c.transform(id, to, p)
		}
		peers[to] = p
	}
	if err := c.nodes[id].Run(peers, c.endpoints[id].InstanceID()); err != nil {
		c.t.Fatal(err)
	}
}
func (c *cluster) stop(id int) {
	c.nodes[id].Stop()
	c.endpoints[id].Unregister()
	c.collectCancel[id]()
}
func (c *cluster) restart(id int) { c.prepare(id); c.run(id) }
func (c *cluster) isolate(id int) {
	links := c.net.Snapshot().Links
	for to := range core.NodeCount {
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

func (c *cluster) message(id, index int) (core.ApplyMsg, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	m, ok := c.history[id][index]
	return m, ok
}
func (c *cluster) applied(index int, ids ...int) {
	c.t.Helper()
	if len(ids) == 0 {
		for id := range core.NodeCount {
			ids = append(ids, id)
		}
	}
	waitFor(c.t, 5*time.Second, fmt.Sprintf("applied index %d on %v", index, ids), func() bool {
		for _, id := range ids {
			if c.nodes[id].State().LastApplied < index {
				return false
			}
			if _, ok := c.message(id, index); !ok {
				return false
			}
		}
		return true
	})
}
