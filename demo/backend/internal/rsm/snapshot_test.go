package rsm

import (
	"bytes"
	"context"
	"kvserver-demo/internal/codec"
	"kvserver-demo/internal/core"
	"kvserver-demo/internal/kv"
	"sync"
	"sync/atomic"
	"testing"
)

type snapshotConsensus struct {
	fakeConsensus
	mu       sync.Mutex
	data     []byte
	boundary atomic.Int64
}

func (f *snapshotConsensus) State() core.NodeState {
	return core.NodeState{StateBytes: DefaultSnapshotBytes, SnapshotIndex: int(f.boundary.Load()), LastLogIndex: int(f.ack.Load())}
}
func (f *snapshotConsensus) Snapshot(index int, raw []byte) error {
	f.mu.Lock()
	f.data = bytes.Clone(raw)
	f.mu.Unlock()
	f.boundary.Store(int64(index))
	return nil
}
func snapshotRaw(t *testing.T, index, term int, value string) []byte {
	t.Helper()
	machine := kv.New()
	_, err := machine.Apply(kv.Command{Operation: kv.Put, Key: "key", Value: value})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := machine.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := codec.Encode(snapshotData{Format: 1, LastApplied: index, LastTerm: term, State: raw})
	if err != nil {
		t.Fatal(err)
	}
	return encoded
}
func TestSnapshotCapturesExactAppliedBoundary(t *testing.T) {
	f := &snapshotConsensus{}
	f.term.Store(1)
	f.leader.Store(true)
	f.start = func(context.Context, any) (int, int, error) { return 0, 1, nil }
	ch := make(chan core.ApplyMsg)
	r, err := New(Config{InstanceID: "snapshot-source", Consensus: f, Machine: kv.New(), ApplyCh: ch, Snapshots: f, SnapshotBytes: DefaultSnapshotBytes})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(r.Stop)
	send(t, ch, core.ApplyMsg{CommandValid: true, Command: Op{InstanceID: "other", Sequence: 1, Request: kv.Command{Operation: kv.Put, Key: "key", Value: "one"}}, CommandIndex: 1, CommandTerm: 1})
	await(t, "snapshot boundary one", func() bool { return r.Stats().SnapshotsCreated == 1 })
	f.mu.Lock()
	raw := bytes.Clone(f.data)
	f.mu.Unlock()
	data, err := decodeSnapshot(raw, 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	machine := kv.New()
	if err := machine.Restore(data.State); err != nil {
		t.Fatal(err)
	}
	if machine.View()["key"].Value != "one" || machine.View()["key"].Version != 1 {
		t.Fatal("snapshot state was from a different boundary")
	}
	send(t, ch, core.ApplyMsg{CommandValid: true, Internal: true, CommandIndex: 2, CommandTerm: 1})
	await(t, "no-op index is snapshotted", func() bool { return r.Stats().SnapshotsCreated == 2 })
	f.mu.Lock()
	raw = bytes.Clone(f.data)
	f.mu.Unlock()
	data, err = decodeSnapshot(raw, 2, 1)
	if err != nil {
		t.Fatal(err)
	}
	if err := machine.Restore(data.State); err != nil {
		t.Fatal(err)
	}
	if machine.View()["key"].Version != 1 {
		t.Fatal("internal no-op mutated snapshot KV")
	}
}
func TestInitialRecoveryBeforeReaderStarts(t *testing.T) {
	raw := snapshotRaw(t, 7, 2, "restored")
	f := &fakeConsensus{}
	f.term.Store(3)
	f.leader.Store(true)
	calls := make(chan started, 1)
	f.start = func(_ context.Context, value any) (int, int, error) {
		calls <- started{op: value.(Op), index: 8}
		return 8, 3, nil
	}
	ch := make(chan core.ApplyMsg)
	r, err := New(Config{InstanceID: "new-incarnation", Consensus: f, Machine: kv.New(), ApplyCh: ch, Recovery: Recovery{Index: 7, Term: 2, Snapshot: raw}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(r.Stop)
	raw[0] ^= 0xff
	index, view := r.View()
	if index != 7 || view["key"].Value != "restored" {
		t.Fatal("recovery not completed before New returned")
	}
	done := submitAsync(r, context.Background(), kv.Command{Operation: kv.Get, Key: "key"})
	call := receive(t, calls)
	ready(t, r, 8)
	send(t, ch, core.ApplyMsg{CommandValid: true, Command: call.op, CommandIndex: 8, CommandTerm: 3})
	if err := receive(t, done); err != nil {
		t.Fatal(err)
	}
}
func TestInstalledSnapshotClearsCoveredWaitersAndRejectsRollback(t *testing.T) {
	calls := make(chan started, 3)
	var index atomic.Int32
	r, _, ch := fixture(t, func(_ context.Context, value any) (int, int, error) {
		i := int(index.Add(1))
		calls <- started{value.(Op), i}
		return i, 1, nil
	})
	first := submitAsync(r, context.Background(), kv.Command{Operation: kv.Put, Key: "pending-one"})
	receive(t, calls)
	ready(t, r, 1)
	second := submitAsync(r, context.Background(), kv.Command{Operation: kv.Put, Key: "pending-two"})
	receive(t, calls)
	ready(t, r, 2)
	raw := snapshotRaw(t, 2, 1, "from leader")
	send(t, ch, core.ApplyMsg{SnapshotValid: true, SnapshotIndex: 2, SnapshotTerm: 1, Snapshot: raw})
	for _, done := range []<-chan error{first, second} {
		if err := receive(t, done); err == nil || !MayHaveExecuted(err) {
			t.Fatalf("covered request returned success: %v", err)
		}
	}
	await(t, "installed snapshot applied", func() bool { return r.Stats().LastApplied == 2 && r.Stats().SnapshotsInstalled == 1 })
	send(t, ch, core.ApplyMsg{SnapshotValid: true, SnapshotIndex: 1, SnapshotTerm: 1, Snapshot: []byte("old corrupt snapshot")})
	last, view := r.View()
	if last != 2 || view["key"].Value != "from leader" || r.Err() != nil {
		t.Fatal("stale snapshot changed applied state")
	}
	next := submitAsync(r, context.Background(), kv.Command{Operation: kv.Get, Key: "key"})
	call := receive(t, calls)
	ready(t, r, 3)
	send(t, ch, core.ApplyMsg{CommandValid: true, Command: call.op, CommandIndex: 3, CommandTerm: 1})
	if err := receive(t, next); err != nil {
		t.Fatal(err)
	}
	if r.Stats().Waiters != 0 {
		t.Fatal("covered waiters leaked")
	}
}
func TestCorruptSnapshotBoundariesFailRecoveryAndInstall(t *testing.T) {
	f := &fakeConsensus{}
	f.term.Store(1)
	f.leader.Store(true)
	f.start = func(context.Context, any) (int, int, error) { return 1, 1, nil }
	for _, recovery := range []Recovery{
		{Index: 2, Term: 1, Snapshot: []byte("corrupt")},
		{Index: 3, Term: 1, Snapshot: snapshotRaw(t, 2, 1, "x")},
		{Index: 2, Term: 2, Snapshot: snapshotRaw(t, 2, 1, "x")},
	} {
		if r, err := New(Config{InstanceID: "corrupt", Consensus: f, Machine: kv.New(), ApplyCh: make(chan core.ApplyMsg), Recovery: recovery}); err == nil {
			r.Stop()
			t.Fatal("invalid snapshot started tasks")
		}
	}
	r, _, ch := fixture(t, f.start)
	send(t, ch, core.ApplyMsg{SnapshotValid: true, SnapshotIndex: 2, SnapshotTerm: 1, Snapshot: snapshotRaw(t, 3, 1, "wrong boundary")})
	await(t, "corrupt install reported", func() bool { return r.Err() != nil })
	index, view := r.View()
	if index != 0 || len(view) != 0 {
		t.Fatal("invalid install changed state")
	}
}
