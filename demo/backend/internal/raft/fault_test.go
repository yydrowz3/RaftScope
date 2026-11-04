package raft

import (
	"context"
	"fmt"
	"reflect"
	"sync/atomic"
	"testing"
	"time"

	"kvserver-demo/internal/core"
)

func propose(t *testing.T, r *Raft, command string) int {
	t.Helper()
	index, _, err := r.Start(context.Background(), command)
	if err != nil {
		t.Fatal(err)
	}
	return index
}

func TestFaultPartitionRestartSnapshotConvergence(t *testing.T) {
	c := newCluster(t, 2026110441)
	old := c.leader()
	prefix := 0
	for i := range 12 {
		prefix = propose(t, c.nodes[old], fmt.Sprintf("prefix-%d", i))
	}
	c.applied(prefix, 0, 1, 2)
	c.isolate(old)
	orphan := propose(t, c.nodes[old], "minority-tail")
	leader := c.leader(old)
	last := 0
	for i := range 30 {
		last = propose(t, c.nodes[leader], fmt.Sprintf("majority-%d", i))
	}
	majority := []int{}
	for id := range NodeCount {
		if id != old {
			majority = append(majority, id)
		}
	}
	c.applied(last, majority...)
	boundary := last - 5
	if err := c.nodes[leader].Snapshot(boundary, []byte(fmt.Sprintf("snapshot-%d", boundary))); err != nil {
		t.Fatal(err)
	}
	if c.nodes[old].State().CommitIndex >= orphan {
		t.Fatal("minority tail committed")
	}
	oldInstance := c.nodes[old].State().InstanceID
	c.stop(old)
	c.restart(old)
	if c.nodes[old].State().InstanceID == oldInstance {
		t.Fatal("restart reused incarnation")
	}
	c.heal()
	c.leader()
	c.applied(last, 0, 1, 2)
	msg, ok := c.message(old, boundary)
	if !ok || !msg.SnapshotValid {
		t.Fatalf("partitioned restart did not install snapshot: %+v", msg)
	}
	for id := range NodeCount {
		msg, _ := c.message(id, last)
		if msg.Command != "majority-29" {
			t.Fatalf("node %d did not converge: %+v", id, msg)
		}
		c.mu.Lock()
		for _, applied := range c.history[id] {
			if applied.Command == "minority-tail" {
				t.Error("minority tail entered committed history")
			}
		}
		c.mu.Unlock()
	}
	// Recreate every instance from its own paired store, including nodes with
	// different snapshot boundaries, and recover without a user write first.
	for id := range NodeCount {
		c.stop(id)
	}
	for id := range NodeCount {
		c.prepare(id)
	}
	for id := range NodeCount {
		c.run(id)
	}
	leader = c.leader()
	waitFor(t, 4*time.Second, "recovered prefix committed by leader no-op", func() bool {
		for _, r := range c.nodes {
			if r.State().LastApplied <= last {
				return false
			}
		}
		return true
	})
	final := propose(t, c.nodes[leader], "after full restart")
	c.applied(final, 0, 1, 2)
	for id := range NodeCount {
		msg, _ := c.message(id, final)
		if msg.Command != "after full restart" {
			t.Fatalf("node %d lost post-restart write", id)
		}
	}
}

func TestFaultSnapshotAcrossLeaderChange(t *testing.T) {
	c := newCluster(t, 2026110442)
	old := c.leader()
	c.applied(1, 0, 1, 2)
	lagger := (old + 1) % NodeCount
	survivor := (old + 2) % NodeCount
	c.stop(lagger)
	last := 0
	for i := range 24 {
		last = propose(t, c.nodes[old], fmt.Sprintf("saved-%d", i))
	}
	c.applied(last, old, survivor)
	boundary := last - 3
	for _, id := range []int{old, survivor} {
		if err := c.nodes[id].Snapshot(boundary, []byte("shared snapshot")); err != nil {
			t.Fatal(err)
		}
	}
	c.stop(old)
	observe(t, ElectionMax+HeartbeatInterval, "single survivor elected without a quorum", func() bool { _, leader := c.nodes[survivor].GetState(); return !leader })
	c.restart(lagger)
	leader := c.leader(old)
	if leader != survivor {
		t.Fatal("node missing committed history won election")
	}
	index := propose(t, c.nodes[leader], "new leader after compaction")
	c.applied(index, survivor, lagger)
	installed, _ := c.message(lagger, boundary)
	if !installed.SnapshotValid || string(installed.Snapshot) != "shared snapshot" {
		t.Fatalf("new leader did not install snapshot: %+v", installed)
	}
	c.restart(old)
	c.applied(index, 0, 1, 2)
	for id := range NodeCount {
		msg, _ := c.message(id, index)
		if msg.Command != "new leader after compaction" {
			t.Fatalf("node %d diverged after leader replacement", id)
		}
	}
}

type replyGate struct {
	enabled    atomic.Bool
	from       atomic.Int32
	term       atomic.Int64
	entered    atomic.Int32
	active     atomic.Int32
	successful atomic.Int32
	release    chan struct{}
}
type gatedPeer struct {
	core.Peer
	gate *replyGate
	from int
}

func (p gatedPeer) AppendEntries(ctx context.Context, args core.AppendEntriesArgs) (core.AppendEntriesReply, error) {
	reply, err := p.Peer.AppendEntries(ctx, args)
	if err != nil || !p.gate.enabled.Load() || int(p.gate.from.Load()) != p.from || args.Term != int(p.gate.term.Load()) || len(args.Entries) == 0 {
		return reply, err
	}
	p.gate.active.Add(1)
	defer p.gate.active.Add(-1)
	p.gate.entered.Add(1)
	select {
	case <-ctx.Done():
		return core.AppendEntriesReply{}, ctx.Err()
	case <-p.gate.release:
		if ctx.Err() != nil {
			return core.AppendEntriesReply{}, ctx.Err()
		}
		p.gate.successful.Add(1)
		return reply, nil
	}
}

func TestFaultDelayedOldTermResponsesDoNotAdvanceFormerLeader(t *testing.T) {
	gate := &replyGate{release: make(chan struct{})}
	c := newClusterWithPeers(t, 2026110443, func(from, to int, p core.Peer) core.Peer { return gatedPeer{Peer: p, gate: gate, from: from} })
	old := c.leader()
	c.applied(1, 0, 1, 2)
	term, _ := c.nodes[old].GetState()
	gate.from.Store(int32(old))
	gate.term.Store(int64(term))
	gate.enabled.Store(true)
	held := propose(t, c.nodes[old], "held response")
	waitFor(t, time.Second, "two delivered replies held", func() bool { return gate.active.Load() == 2 })
	r := c.nodes[old]
	r.mu.Lock()
	before := r.matchIndex
	last, lastTerm := r.last(), r.termAt(r.last())
	r.mu.Unlock()
	candidate := (old + 1) % NodeCount
	reply, err := r.RequestVote(context.Background(), core.RequestVoteArgs{Term: term + 1, CandidateID: core.NodeID(candidate), LastLogIndex: last, LastLogTerm: lastTerm})
	if err != nil || !reply.VoteGranted {
		t.Fatalf("step-down vote=%+v %v", reply, err)
	}
	close(gate.release)
	waitFor(t, time.Second, "held successful responses released", func() bool { return gate.active.Load() == 0 })
	if gate.successful.Load() != 2 {
		t.Fatal("test did not deliver both delayed successful replies before their deadlines")
	}
	observe(t, 2*HeartbeatInterval, "stale response advanced former leader", func() bool {
		r.mu.Lock()
		defer r.mu.Unlock()
		return reflect.DeepEqual(r.matchIndex, before) && r.commitIndex < held && r.role != core.Leader
	})
	c.nodes[candidate].mu.Lock()
	c.nodes[candidate].campaignLocked()
	c.nodes[candidate].mu.Unlock()
	leader := c.leader(old)
	next := propose(t, c.nodes[leader], "after stale responses")
	c.applied(next, 0, 1, 2)
	for id := range NodeCount {
		msg, _ := c.message(id, held)
		if msg.Command != "held response" {
			t.Fatalf("node %d lost the majority-replicated old-term entry: %+v", id, msg)
		}
	}
}
