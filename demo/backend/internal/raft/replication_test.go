package raft

import (
	"context"
	"errors"
	"fmt"
	"math/rand"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"kvserver-demo/internal/codec"
	"kvserver-demo/internal/core"
	"kvserver-demo/internal/storage"
)

type testCommand struct{ Values map[string][]byte }

func init() { codec.RegisterCommand(testCommand{}) }

type grantPeer struct{ quietPeer }

func (grantPeer) RequestVote(_ context.Context, args core.RequestVoteArgs) (core.RequestVoteReply, error) {
	return core.RequestVoteReply{Term: args.Term, VoteGranted: true}, nil
}
func (grantPeer) AppendEntries(_ context.Context, args core.AppendEntriesArgs) (core.AppendEntriesReply, error) {
	return core.AppendEntriesReply{Term: args.Term, Success: true}, nil
}

func TestReplicationConcurrentStartAndAppliedOrder(t *testing.T) {
	c := newCluster(t, 2026110421)
	leader := c.leader()
	c.applied(1)
	const count = 24
	type result struct {
		index, term int
		command     string
		err         error
	}
	results := make(chan result, count)
	var wg sync.WaitGroup
	for i := range count {
		wg.Add(1)
		go func() {
			defer wg.Done()
			command := fmt.Sprintf("command-%d", i)
			index, term, err := c.nodes[leader].Start(context.Background(), command)
			results <- result{index, term, command, err}
		}()
	}
	wg.Wait()
	close(results)
	expected := make(map[int]string)
	last := 0
	for result := range results {
		if result.err != nil {
			t.Fatal(result.err)
		}
		if _, ok := expected[result.index]; ok {
			t.Fatal("duplicate proposal index")
		}
		expected[result.index] = result.command
		last = max(last, result.index)
	}
	c.applied(last)
	for id := range core.NodeCount {
		for index, command := range expected {
			msg, ok := c.message(id, index)
			if !ok || msg.Internal || !msg.CommandValid || msg.Command != command {
				t.Fatalf("node=%d index=%d message=%+v want=%q", id, index, msg, command)
			}
		}
		first, _ := c.message(id, 1)
		if !first.Internal || first.Command != nil {
			t.Fatalf("leader no-op is not distinguished: %+v", first)
		}
	}
}

func TestProposalAndApplyOwnership(t *testing.T) {
	c := newCluster(t, 2026110422)
	leader := c.leader()
	command := testCommand{Values: map[string][]byte{"k": []byte("value")}}
	index, _, err := c.nodes[leader].Start(context.Background(), command)
	if err != nil {
		t.Fatal(err)
	}
	command.Values["k"][0] = 'X'
	c.applied(index)
	msg, _ := c.message(leader, index)
	if string(msg.Command.(testCommand).Values["k"]) != "value" {
		t.Fatal("proposal kept caller aliases")
	}
	msg.Command.(testCommand).Values["k"][0] = 'Y'
	for _, r := range c.nodes {
		r.mu.Lock()
		value := string(r.log[index-r.base()].Command.(testCommand).Values["k"])
		r.mu.Unlock()
		if value != "value" {
			t.Fatal("apply message aliases a raft log")
		}
	}
}

func TestMinorityDoesNotCommitAndConflictingSuffixIsReplaced(t *testing.T) {
	c := newCluster(t, 2026110423)
	old := c.leader()
	c.applied(1)
	c.isolate(old)
	orphan, _, err := c.nodes[old].Start(context.Background(), "orphan")
	if err != nil {
		t.Fatal(err)
	}
	next := c.leader(old)
	winner, _, err := c.nodes[next].Start(context.Background(), "winner")
	if err != nil {
		t.Fatal(err)
	}
	ids := []int{}
	for id := range core.NodeCount {
		if id != old {
			ids = append(ids, id)
		}
	}
	c.applied(winner, ids...)
	observe(t, 2*HeartbeatInterval, "isolated leader committed without a majority", func() bool { return c.nodes[old].State().CommitIndex < orphan })
	c.heal()
	c.leader()
	c.applied(winner)
	for id := range core.NodeCount {
		msg, _ := c.message(id, winner)
		if msg.Command != "winner" {
			t.Fatalf("node %d did not converge: %+v", id, msg)
		}
		for index := 1; index <= winner; index++ {
			msg, _ := c.message(id, index)
			if msg.Command == "orphan" {
				t.Fatal("uncommitted minority command was applied")
			}
		}
	}
}

func TestNewLeaderNoopCommitsRecoveredLogWithoutUserWrites(t *testing.T) {
	c := newCluster(t, 2026110424)
	for id := range core.NodeCount {
		c.stop(id)
	}
	for id := range core.NodeCount {
		saveFixture(t, c.stores[id], persistentState{Version: 1, Term: 10, VotedFor: -1, Log: []core.LogEntry{{}, {Index: 1, Term: 10, Command: "recovered"}}}, nil)
		c.prepare(id)
	}
	for id := range core.NodeCount {
		c.run(id)
	}
	c.leader()
	c.applied(2)
	for id := range core.NodeCount {
		first, _ := c.message(id, 1)
		second, _ := c.message(id, 2)
		if first.Command != "recovered" || !second.Internal {
			t.Fatalf("node %d did not apply old entry plus no-op: %+v %+v", id, first, second)
		}
	}
}

func TestFullLogDoesNotBypassNoopCapacityOrCommitOldTerm(t *testing.T) {
	store := storage.New()
	entries := []core.LogEntry{{}}
	for index := 1; index <= MaxRetainedEntries; index++ {
		entries = append(entries, core.LogEntry{Index: index, Term: 1, Command: index})
	}
	saveFixture(t, store, persistentState{Version: 1, Term: 1, VotedFor: -1, Log: entries}, nil)
	r := unitNode(t, store, grantPeer{})
	r.mu.Lock()
	r.campaignLocked()
	r.mu.Unlock()
	waitFor(t, time.Second, "full-log leader", func() bool { _, yes := r.GetState(); return yes })
	if _, _, err := r.Start(context.Background(), "extra"); !errors.Is(err, ErrCapacity) {
		t.Fatalf("capacity error=%v", err)
	}
	observe(t, 2*HeartbeatInterval, "old-term log committed without a current-term entry", func() bool {
		state := r.State()
		return state.CommitIndex == 0 && state.LastLogIndex == MaxRetainedEntries
	})
	// A legitimate newer leader can replace the uncommitted suffix, freeing
	// capacity without disabling existing replication or exceeding the cap.
	reply, err := r.AppendEntries(context.Background(), core.AppendEntriesArgs{Term: 3, LeaderID: 1, Entries: []core.LogEntry{{Index: 1, Term: 3, Command: "replacement"}}})
	if err != nil || !reply.Success {
		t.Fatalf("capacity blocked replacement: %+v %v", reply, err)
	}
	r.mu.Lock()
	r.campaignLocked()
	r.mu.Unlock()
	waitFor(t, time.Second, "leader after capacity recovery", func() bool { _, yes := r.GetState(); return yes })
	if _, _, err := r.Start(context.Background(), "fits after truncation"); err != nil {
		t.Fatalf("proposal capacity did not recover: %v", err)
	}

}

func TestCapacityDoesNotStopFollowerCatchup(t *testing.T) {
	c := newCluster(t, 2026110425)
	leader := c.leader()
	c.applied(1)
	lagger := (leader + 1) % core.NodeCount
	c.stop(lagger)
	for i := 1; i < MaxRetainedEntries; i++ {
		if _, _, err := c.nodes[leader].Start(context.Background(), i); err != nil {
			t.Fatalf("proposal %d: %v", i, err)
		}
	}
	if _, _, err := c.nodes[leader].Start(context.Background(), "overflow"); !errors.Is(err, ErrCapacity) {
		t.Fatalf("overflow=%v", err)
	}
	c.restart(lagger)
	c.applied(MaxRetainedEntries)
	if err := c.nodes[leader].Snapshot(MaxRetainedEntries/2, []byte("capacity snapshot")); err != nil {
		t.Fatal(err)
	}
	index, _, err := c.nodes[leader].Start(context.Background(), "after compaction")
	if err != nil {
		t.Fatalf("snapshot did not release proposal capacity: %v", err)
	}
	c.applied(index)

}

func TestStopUnblocksApplyAndApplicationNeedsAck(t *testing.T) {
	apply := make(chan core.ApplyMsg)
	t.Log("raft seed=9")
	r, err := New(Config{ID: 0, Storage: storage.New(), ApplyCh: apply, Random: rand.New(rand.NewSource(9))})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(r.Stop)
	if err := r.Run(testPeers(grantPeer{}), "blocked-apply"); err != nil {
		t.Fatal(err)
	}
	r.mu.Lock()
	r.campaignLocked()
	r.mu.Unlock()
	waitFor(t, time.Second, "committed no-op", func() bool { return r.State().CommitIndex == 1 })
	if r.State().LastApplied != 0 {
		t.Fatal("channel delivery was reported as state machine application")
	}
	if err := r.AckApplied(2); !errors.Is(err, ErrInvalidApply) {
		t.Fatalf("ack of uncommitted entry=%v", err)
	}
	done := make(chan struct{})
	go func() { r.Stop(); close(done) }()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("Stop blocked on apply send")
	}
	close(apply) // All senders have exited; Raft leaves this ownership to its caller.
}

func TestFollowerOnlyCommitsMatchedPrefix(t *testing.T) {
	store := storage.New()
	saveFixture(t, store, persistentState{Version: 1, Term: 2, VotedFor: -1, Log: []core.LogEntry{{}, {Index: 1, Term: 1, Command: "shared"}, {Index: 2, Term: 2, Command: "divergent"}}}, nil)
	r := unitNode(t, store, quietPeer{})
	reply, err := r.AppendEntries(context.Background(), core.AppendEntriesArgs{Term: 3, LeaderID: 1, PrevLogIndex: 1, PrevLogTerm: 1, LeaderCommit: 2})
	if err != nil || !reply.Success || r.State().CommitIndex != 1 {
		t.Fatalf("heartbeat committed unproven suffix: %+v %v state=%+v", reply, err, r.State())
	}
}

type slowAppendPeer struct {
	grantPeer
	active, max atomic.Int32
}

func (p *slowAppendPeer) AppendEntries(ctx context.Context, args core.AppendEntriesArgs) (core.AppendEntriesReply, error) {
	active := p.active.Add(1)
	defer p.active.Add(-1)
	for old := p.max.Load(); active > old && !p.max.CompareAndSwap(old, active); old = p.max.Load() {
	}
	<-ctx.Done()
	return core.AppendEntriesReply{}, ctx.Err()
}
func TestOneReplicationWorkerPerPeer(t *testing.T) {
	slow := &slowAppendPeer{}
	t.Log("raft seed=2026110426")
	r, err := New(Config{ID: 0, Storage: storage.New(), Random: rand.New(rand.NewSource(2026110426))})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(r.Stop)
	if err := r.Run(testPeersWithSlow(slow), "one-worker"); err != nil {
		t.Fatal(err)
	}
	r.mu.Lock()
	r.campaignLocked()
	r.mu.Unlock()
	waitFor(t, time.Second, "leader with slow follower", func() bool { _, yes := r.GetState(); return yes && slow.active.Load() == 1 })
	for i := range 30 {
		if _, _, err := r.Start(context.Background(), i); err != nil {
			t.Fatal(err)
		}
	}
	observe(t, 3*HeartbeatInterval, "overlapping replication tasks", func() bool { return slow.max.Load() <= 1 })
	r.Stop()
	if slow.active.Load() != 0 {
		t.Fatal("slow replication survived Stop")
	}
}

func TestTwoThreePartitionRequiresThreeReplicas(t *testing.T) {
	c := newCluster(t, 2026110427)
	old := c.leader()
	c.applied(1)
	partner := (old + 1) % core.NodeCount
	minority := map[int]bool{old: true, partner: true}
	links := c.net.Snapshot().Links
	majority := []int{}
	for i := range links {
		if !minority[i] {
			majority = append(majority, i)
		}
		for j := range links[i] {
			links[i][j] = minority[i] == minority[j]
		}
	}
	if err := c.net.SetLinks(links); err != nil {
		t.Fatal(err)
	}
	orphan := propose(t, c.nodes[old], "two-replica minority")
	next := c.leader(old, partner)
	winner := propose(t, c.nodes[next], "three-replica majority")
	c.applied(winner, majority...)
	observe(t, 2*HeartbeatInterval, "two-replica partition committed", func() bool {
		return c.nodes[old].State().CommitIndex < orphan && c.nodes[partner].State().CommitIndex < orphan
	})
	c.heal()
	c.leader()
	c.applied(winner)
	for id := range core.NodeCount {
		msg, ok := c.message(id, winner)
		if !ok || msg.Command != "three-replica majority" {
			t.Fatalf("node %d failed convergence: %+v", id, msg)
		}
		c.mu.Lock()
		for _, msg := range c.history[id] {
			if msg.Command == "two-replica minority" {
				t.Error("minority command applied")
			}
		}
		c.mu.Unlock()
	}
}
