package raft

import (
	"context"
	"errors"
	"math/rand"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"kvserver-demo/internal/codec"
	"kvserver-demo/internal/core"
	"kvserver-demo/internal/storage"
)

func TestElectionAndLeaderReplacement(t *testing.T) {
	c := newCluster(t, 2026110401)
	leader := c.leader()
	term, _ := c.nodes[leader].GetState()
	observe(t, 3*HeartbeatInterval, "healthy leader changed term", func() bool {
		current, yes := c.nodes[leader].GetState()
		return yes && current == term
	})
	c.stop(leader)
	next := c.leader(leader)
	if current, _ := c.nodes[next].GetState(); current <= term {
		t.Fatalf("replacement term=%d, previous=%d", current, term)
	}
}

func TestCandidateCompetition(t *testing.T) {
	c := newCluster(t, 2026110402)
	// Start all campaigns before any vote worker can acquire a node lock.
	for _, r := range c.nodes {
		r.mu.Lock()
	}
	for _, r := range c.nodes {
		r.campaignLocked()
	}
	for _, r := range c.nodes {
		if r.role != core.Candidate || r.votedFor != int(r.id) {
			t.Error("campaign did not persist a self vote")
		}
	}
	for _, r := range c.nodes {
		r.mu.Unlock()
	}
	c.leader()
}

func TestMinorityCannotElect(t *testing.T) {
	c := newCluster(t, 2026110403)
	c.isolate(0)
	c.leader(0)
	observe(t, 2*ElectionMax, "isolated candidate became leader", func() bool { _, leader := c.nodes[0].GetState(); return !leader })
	if term, _ := c.nodes[0].GetState(); term == 0 {
		t.Fatal("isolated node did not attempt elections")
	}
}

type quietPeer struct{ wait func(context.Context) }

func (p quietPeer) RequestVote(ctx context.Context, _ core.RequestVoteArgs) (core.RequestVoteReply, error) {
	if p.wait != nil {
		p.wait(ctx)
	}
	return core.RequestVoteReply{}, errors.New("unavailable")
}
func (p quietPeer) AppendEntries(ctx context.Context, _ core.AppendEntriesArgs) (core.AppendEntriesReply, error) {
	if p.wait != nil {
		p.wait(ctx)
	}
	return core.AppendEntriesReply{}, errors.New("unavailable")
}
func (p quietPeer) InstallSnapshot(ctx context.Context, _ core.InstallSnapshotArgs) (core.InstallSnapshotReply, error) {
	if p.wait != nil {
		p.wait(ctx)
	}
	return core.InstallSnapshotReply{}, errors.New("unavailable")
}
func unitNode(t *testing.T, store core.Storage, peer core.Peer) *Raft {
	t.Helper()
	t.Log("raft seed=7")
	r, err := New(Config{ID: 0, Storage: store, Random: rand.New(rand.NewSource(7))})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(r.Stop)
	if err := r.Run(testPeers(peer), "unit-instance"); err != nil {
		t.Fatal(err)
	}
	return r
}
func saveFixture(t *testing.T, store core.Storage, state persistentState, snapshot []byte) {
	t.Helper()
	data, err := codec.Encode(state)
	if err != nil {
		t.Fatal(err)
	}
	store.Save(data, snapshot)
}

func TestTermVoteRecoveryKeepsSnapshotPair(t *testing.T) {
	store := storage.New()
	saveFixture(t, store, persistentState{Version: 1, Term: 5, VotedFor: 1, Log: []core.LogEntry{{Index: 2, Term: 3}}}, []byte("machine snapshot"))
	r := unitNode(t, store, quietPeer{})
	initial := r.InitialSnapshot()
	if initial.Index != 2 || initial.Term != 3 || string(initial.Snapshot) != "machine snapshot" {
		t.Fatalf("initial recovery=%+v", initial)
	}
	initial.Snapshot[0] = 'X'
	r.mu.Lock()
	deadline := r.electionDeadline
	r.mu.Unlock()
	denied, err := r.RequestVote(context.Background(), core.RequestVoteArgs{Term: 8, CandidateID: 2, LastLogIndex: 1, LastLogTerm: 1})
	if err != nil || denied.VoteGranted || denied.Term != 8 {
		t.Fatalf("stale-log vote=%+v,%v", denied, err)
	}
	r.mu.Lock()
	if !r.electionDeadline.Equal(deadline) {
		t.Error("denied vote reset the election timer")
	}
	r.mu.Unlock()
	args := core.RequestVoteArgs{Term: 9, CandidateID: 2, LastLogIndex: 2, LastLogTerm: 3}
	granted, err := r.RequestVote(context.Background(), args)
	if err != nil || !granted.VoteGranted {
		t.Fatalf("grant=%+v,%v", granted, err)
	}
	r.Stop()
	_, snapshot := store.Load()
	if string(snapshot) != "machine snapshot" {
		t.Fatal("term persistence overwrote paired snapshot")
	}
	restarted := unitNode(t, store, quietPeer{})
	args.CandidateID = 1
	reply, err := restarted.RequestVote(context.Background(), args)
	if err != nil || reply.Term != 9 || reply.VoteGranted {
		t.Fatalf("forgot persisted vote: %+v,%v", reply, err)
	}
	args.CandidateID = 2
	reply, err = restarted.RequestVote(context.Background(), args)
	if err != nil || !reply.VoteGranted {
		t.Fatalf("same-candidate retry denied: %+v,%v", reply, err)
	}
	if string(restarted.InitialSnapshot().Snapshot) != "machine snapshot" {
		t.Fatal("recovery snapshot leaked aliases")
	}
}

func TestCorruptRecoveryFailsWithoutOverwritingStorage(t *testing.T) {
	for _, tc := range []struct {
		name            string
		state, snapshot []byte
	}{
		{"bad gob", []byte("corrupt"), nil}, {"orphan snapshot", nil, []byte("snapshot")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := storage.New()
			store.Save(tc.state, tc.snapshot)
			if r, err := New(Config{ID: 0, Storage: store}); err == nil {
				r.Stop()
				t.Fatal("corruption silently reset")
			}
			got, _ := store.Load()
			if string(got) != string(tc.state) {
				t.Fatal("startup overwrote corrupt state")
			}
		})
	}
	for _, state := range []persistentState{
		{Version: 2, VotedFor: -1, Log: []core.LogEntry{{}}},
		{Version: 1, Term: 1, VotedFor: core.NodeCount, Log: []core.LogEntry{{}}},
		{Version: 1, Term: 1, VotedFor: -1},
		{Version: 1, Term: 1, VotedFor: -1, Log: []core.LogEntry{{}, {Index: 2, Term: 1}}},
	} {
		store := storage.New()
		saveFixture(t, store, state, nil)
		if r, err := New(Config{ID: 0, Storage: store}); err == nil {
			r.Stop()
			t.Fatalf("invalid persisted metadata accepted: %+v", state)
		}
	}
}

func TestStopCancelsWorkersAndIsRepeatable(t *testing.T) {
	entered := make(chan struct{}, core.NodeCount-1)
	var active atomic.Int32
	r := unitNode(t, storage.New(), quietPeer{wait: func(ctx context.Context) { active.Add(1); defer active.Add(-1); entered <- struct{}{}; <-ctx.Done() }})
	r.mu.Lock()
	r.campaignLocked()
	r.mu.Unlock()
	waitFor(t, time.Second, "all vote RPCs active", func() bool { return active.Load() == core.NodeCount-1 })
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() { defer wg.Done(); r.Stop() }()
	}
	done := make(chan struct{})
	go func() { wg.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("Stop did not join workers")
	}
	if active.Load() != 0 || r.State().Running {
		t.Fatal("Stop left active work")
	}
	if _, err := r.RequestVote(context.Background(), core.RequestVoteArgs{}); !errors.Is(err, ErrStopped) {
		t.Fatalf("stopped node accepted RPC: %v", err)
	}
}

func TestBoundedEventsAndCopiedState(t *testing.T) {
	r := unitNode(t, storage.New(), quietPeer{})
	for term := 1; term <= 200; term++ {
		if _, err := r.RequestVote(context.Background(), core.RequestVoteArgs{Term: term, CandidateID: 1}); err != nil {
			t.Fatal(err)
		}
	}
	if r.DroppedEvents() == 0 {
		t.Fatal("unread event queue did not remain bounded")
	}
	s := r.State()
	s.KV["external"] = core.VersionedValue{Value: "x"}
	if len(r.State().KV) != 0 {
		t.Fatal("state exposed a map alias")
	}
	r.Stop()
	for range r.Events() {
	} // Queue is closed after all workers have exited.
}

// Populate every remote slot; Raft.Run requires a peer for each other member.
func testPeers(peer core.Peer) [core.NodeCount]core.Peer {
	var peers [core.NodeCount]core.Peer
	for id := 1; id < core.NodeCount; id++ {
		peers[id] = peer
	}
	return peers
}

func testPeersWithSlow(slow core.Peer) [core.NodeCount]core.Peer {
	peers := testPeers(grantPeer{})
	peers[1] = slow
	return peers
}

func TestTwoSurvivorsCannotElect(t *testing.T) {
	c := newCluster(t, 2026110404)
	for id := 0; id < core.NodeCount-core.NodeCount/2; id++ {
		c.stop(id)
	}
	observe(t, 2*ElectionMax, "two survivors elected without three votes", func() bool {
		for id := core.NodeCount - core.NodeCount/2; id < core.NodeCount; id++ {
			if _, leader := c.nodes[id].GetState(); leader {
				return false
			}
		}
		return true
	})
	for id := core.NodeCount - core.NodeCount/2; id < core.NodeCount; id++ {
		if term, _ := c.nodes[id].GetState(); term == 0 {
			t.Fatal("survivor never attempted election")
		}
	}
}
