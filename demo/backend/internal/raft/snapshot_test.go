package raft

import (
	"context"
	"errors"
	"fmt"
	"math/rand"
	"testing"
	"time"

	"kvserver-demo/internal/codec"
	"kvserver-demo/internal/core"
	"kvserver-demo/internal/storage"
)

func receiveApply(t *testing.T, ch <-chan core.ApplyMsg) core.ApplyMsg {
	t.Helper()
	select {
	case msg := <-ch:
		return msg
	case <-time.After(time.Second):
		t.Fatal("deadline waiting for ApplyMsg")
		return core.ApplyMsg{}
	}
}

func TestSnapshotCompactionBoundaryAndRestart(t *testing.T) {
	c := newCluster(t, 2026110431)
	leader := c.leader()
	last := 0
	for i := range 20 {
		index, _, err := c.nodes[leader].Start(context.Background(), fmt.Sprintf("value-%d", i))
		if err != nil {
			t.Fatal(err)
		}
		last = index
	}
	c.applied(last)
	const boundary = 10
	target := (leader + 1) % core.NodeCount
	old := c.nodes[target].State()
	oldInstance := old.InstanceID
	data := []byte("snapshot at ten")
	if err := c.nodes[target].Snapshot(boundary, data); err != nil {
		t.Fatal(err)
	}
	data[0] = 'X'
	state := c.nodes[target].State()
	if state.SnapshotIndex != boundary || state.FirstLogIndex != boundary+1 || state.LastLogIndex != last || state.CommitIndex != old.CommitIndex || state.LastApplied != old.LastApplied {
		t.Fatalf("compaction boundaries=%+v", state)
	}
	state.Logs[0].Summary = "modified"
	if c.nodes[target].State().Logs[0].Summary == "modified" {
		t.Fatal("State log summaries alias raft")
	}
	if err := c.nodes[target].Snapshot(last+1, nil); !errors.Is(err, ErrInvalidSnapshot) {
		t.Fatalf("unapplied snapshot=%v", err)
	}
	if err := c.nodes[target].Snapshot(boundary-1, []byte("stale")); err != nil {
		t.Fatal(err)
	}
	raw, snapshot := c.stores[target].Load()
	var saved persistentState
	if err := codec.Decode(raw, &saved); err != nil {
		t.Fatal(err)
	}
	if saved.Log[0].Index != boundary || saved.Log[0].Command != nil || saved.Log[0].Internal || string(snapshot) != "snapshot at ten" {
		t.Fatalf("bad saved boundary/pair: %+v %q", saved.Log[0], snapshot)
	}
	c.stop(target)
	c.restart(target)
	initial := c.nodes[target].InitialSnapshot()
	if initial.Index != boundary || initial.Term != saved.Log[0].Term || string(initial.Snapshot) != "snapshot at ten" || c.nodes[target].State().InstanceID == oldInstance {
		t.Fatalf("restart recovery=%+v", initial)
	}
	index, _, err := c.nodes[leader].Start(context.Background(), "after restart")
	if err != nil {
		t.Fatal(err)
	}
	c.applied(index)
	if index <= last {
		t.Fatal("global log index regressed after compaction")
	}
}

func TestLaggingFollowerInstallsSnapshotAndContinuesReplication(t *testing.T) {
	c := newCluster(t, 2026110432)
	leader := c.leader()
	c.applied(1)
	lagger := (leader + 1) % core.NodeCount
	c.stop(lagger)
	last := 0
	for i := range 48 {
		index, _, err := c.nodes[leader].Start(context.Background(), i)
		if err != nil {
			t.Fatal(err)
		}
		last = index
	}
	majority := []int{}
	for id := range core.NodeCount {
		if id != lagger {
			majority = append(majority, id)
		}
	}
	c.applied(last, majority...)
	const boundary = 30
	if err := c.nodes[leader].Snapshot(boundary, []byte("majority snapshot")); err != nil {
		t.Fatal(err)
	}
	c.restart(lagger)
	c.applied(last)
	msg, ok := c.message(lagger, boundary)
	if !ok || !msg.SnapshotValid || msg.CommandValid || msg.SnapshotIndex != boundary || string(msg.Snapshot) != "majority snapshot" {
		t.Fatalf("no actual snapshot installation: %+v", msg)
	}
	if c.nodes[lagger].State().SnapshotIndex != boundary {
		t.Fatal("follower retained wrong snapshot boundary")
	}
	msg.Snapshot[0] = 'X'
	_, saved := c.stores[lagger].Load()
	if string(saved) != "majority snapshot" {
		t.Fatal("applied snapshot aliases durable bytes")
	}
	index, _, err := c.nodes[leader].Start(context.Background(), "after install")
	if err != nil {
		t.Fatal(err)
	}
	c.applied(index)
	for id := range core.NodeCount {
		got, _ := c.message(id, index)
		if got.Command != "after install" {
			t.Fatalf("node %d failed post-snapshot replication", id)
		}
	}
	installed := false
	for {
		select {
		case event := <-c.nodes[lagger].Events():
			if event.Kind == SnapshotInstalled {
				installed = true
			}
		default:
			if !installed {
				t.Fatal("snapshot install was not observed")
			}
			return
		}
	}
}

func TestSnapshotApplicationOrderAndStaleRejection(t *testing.T) {
	store := storage.New()
	log := []core.LogEntry{{}}
	for index := 1; index <= 5; index++ {
		log = append(log, core.LogEntry{Index: index, Term: 1, Command: index})
	}
	saveFixture(t, store, persistentState{Version: 1, Term: 2, VotedFor: -1, Log: log}, nil)
	apply := make(chan core.ApplyMsg)
	t.Log("raft seed=3")
	r, err := New(Config{ID: 0, Storage: store, ApplyCh: apply, Random: rand.New(rand.NewSource(3))})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(r.Stop)
	if err := r.Run(testPeers(quietPeer{}), "snapshot-order"); err != nil {
		t.Fatal(err)
	}
	if reply, err := r.AppendEntries(context.Background(), core.AppendEntriesArgs{Term: 2, LeaderID: 1, PrevLogIndex: 5, PrevLogTerm: 1, LeaderCommit: 2}); err != nil || !reply.Success {
		t.Fatalf("seed commit=%+v %v", reply, err)
	}
	waitFor(t, time.Second, "first command blocked in delivery", func() bool { r.mu.Lock(); defer r.mu.Unlock(); return r.delivered == 1 })
	if _, err := r.InstallSnapshot(context.Background(), core.InstallSnapshotArgs{Term: 2, LeaderID: 1, LastIncludedIndex: 1, LastIncludedTerm: 1, Data: []byte("stale")}); err != nil {
		t.Fatal(err)
	}
	if r.State().SnapshotIndex != 0 {
		t.Fatal("snapshot older than already delivered commands was installed")
	}
	data := []byte("snapshot-three")
	if _, err := r.InstallSnapshot(context.Background(), core.InstallSnapshotArgs{Term: 3, LeaderID: 1, LastIncludedIndex: 3, LastIncludedTerm: 1, Data: data}); err != nil {
		t.Fatal(err)
	}
	data[0] = 'X'
	first := receiveApply(t, apply)
	if !first.CommandValid || first.CommandIndex != 1 {
		t.Fatalf("in-flight command reordered: %+v", first)
	}
	if err := r.AckApplied(1); err != nil {
		t.Fatal(err)
	}
	waitFor(t, time.Second, "snapshot three waiting to send", func() bool { r.mu.Lock(); defer r.mu.Unlock(); return r.pendingSnapshot == nil })
	if _, err := r.InstallSnapshot(context.Background(), core.InstallSnapshotArgs{Term: 3, LeaderID: 1, LastIncludedIndex: 4, LastIncludedTerm: 1, Data: []byte("snapshot-four")}); err != nil {
		t.Fatal(err)
	}
	third := receiveApply(t, apply)
	if !third.SnapshotValid || third.SnapshotIndex != 3 || string(third.Snapshot) != "snapshot-three" {
		t.Fatalf("snapshot three=%+v", third)
	}
	if err := r.AckApplied(3); err != nil {
		t.Fatalf("superseded but delivered snapshot ack=%v", err)
	}
	fourth := receiveApply(t, apply)
	if !fourth.SnapshotValid || fourth.SnapshotIndex != 4 {
		t.Fatalf("snapshot four=%+v", fourth)
	}
	if err := r.AckApplied(4); err != nil {
		t.Fatal(err)
	}
	// The initial recovery object remains the pre-Run pair, despite new saves.
	if initial := r.InitialSnapshot(); initial.Index != 0 || len(initial.Snapshot) != 0 {
		t.Fatalf("initial pair changed during run: %+v", initial)
	}
	if _, err := r.InstallSnapshot(context.Background(), core.InstallSnapshotArgs{Term: 4, LeaderID: 1, LastIncludedIndex: 2, LastIncludedTerm: 1, Data: []byte("old")}); err != nil {
		t.Fatal(err)
	}
	if r.State().SnapshotIndex != 4 || r.State().LastApplied != 4 {
		t.Fatal("stale snapshot rolled state backward")
	}
	if reply, err := r.AppendEntries(context.Background(), core.AppendEntriesArgs{Term: 4, LeaderID: 1, PrevLogIndex: 5, PrevLogTerm: 1, LeaderCommit: 5}); err != nil || !reply.Success {
		t.Fatalf("suffix lost: %+v %v", reply, err)
	}
	fifth := receiveApply(t, apply)
	if !fifth.CommandValid || fifth.CommandIndex != 5 || fifth.Command != 5 {
		t.Fatalf("post-snapshot command=%+v", fifth)
	}
	if err := r.AckApplied(5); err != nil {
		t.Fatal(err)
	}
}

func TestSnapshotDiscardsConflictingUncommittedSuffix(t *testing.T) {
	store := storage.New()
	saveFixture(t, store, persistentState{Version: 1, Term: 2, VotedFor: -1, Log: []core.LogEntry{{}, {Index: 1, Term: 1, Command: "old"}, {Index: 2, Term: 1, Command: "suffix"}}}, nil)
	r := unitNode(t, store, quietPeer{})
	if _, err := r.InstallSnapshot(context.Background(), core.InstallSnapshotArgs{Term: 3, LeaderID: 1, LastIncludedIndex: 2, LastIncludedTerm: 2, Data: []byte("new")}); err != nil {
		t.Fatal(err)
	}
	if state := r.State(); state.SnapshotIndex != 2 || state.LastLogIndex != 2 || state.SnapshotTerm != 2 {
		t.Fatalf("conflicting suffix retained: %+v", state)
	}
}
