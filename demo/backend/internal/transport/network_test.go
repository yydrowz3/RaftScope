package transport

import (
	"context"
	"errors"
	"reflect"
	"sync"
	"testing"
	"time"

	"kvserver-demo/internal/codec"
	"kvserver-demo/internal/core"
)

type handler struct {
	vote     func(context.Context, core.RequestVoteArgs) (core.RequestVoteReply, error)
	entries  func(context.Context, core.AppendEntriesArgs) (core.AppendEntriesReply, error)
	snapshot func(context.Context, core.InstallSnapshotArgs) (core.InstallSnapshotReply, error)
}

func (h *handler) RequestVote(ctx context.Context, args core.RequestVoteArgs) (core.RequestVoteReply, error) {
	if h.vote != nil {
		return h.vote(ctx, args)
	}
	return core.RequestVoteReply{Term: args.Term, VoteGranted: true}, nil
}
func (h *handler) AppendEntries(ctx context.Context, args core.AppendEntriesArgs) (core.AppendEntriesReply, error) {
	if h.entries != nil {
		return h.entries(ctx, args)
	}
	return core.AppendEntriesReply{Term: args.Term, Success: true}, nil
}
func (h *handler) InstallSnapshot(ctx context.Context, args core.InstallSnapshotArgs) (core.InstallSnapshotReply, error) {
	if h.snapshot != nil {
		return h.snapshot(ctx, args)
	}
	return core.InstallSnapshotReply{Term: args.Term}, nil
}

type command struct{ Data map[string][]byte }

func init() { codec.RegisterCommand(command{}) }

func register(t *testing.T, n *Network, id core.NodeID, h core.Peer) *Endpoint {
	t.Helper()
	e, err := n.Register(id, h)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(e.Unregister)
	return e
}

func connect(t *testing.T, source *Endpoint, to core.NodeID) core.Peer {
	t.Helper()
	p, err := source.Peer(to)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func testContext(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	t.Cleanup(cancel)
	return ctx
}

func receive[T any](t *testing.T, ch <-chan T) T {
	t.Helper()
	select {
	case value := <-ch:
		return value
	case <-testContext(t).Done():
		t.Fatal("deadline waiting for test barrier")
		var zero T
		return zero
	}
}

func TestTypedDispatchAndCounters(t *testing.T) {
	n := newNetwork(t)
	source := register(t, n, 0, &handler{})
	destination := register(t, n, 1, &handler{})
	register(t, n, 2, &handler{})
	ctx := testContext(t)
	p := connect(t, source, 1)
	vote, err := p.RequestVote(ctx, core.RequestVoteArgs{Term: 7})
	if err != nil || vote.Term != 7 || !vote.VoteGranted {
		t.Fatalf("vote = %+v, %v", vote, err)
	}
	entries, err := p.AppendEntries(ctx, core.AppendEntriesArgs{Term: 8})
	if err != nil || entries.Term != 8 || !entries.Success {
		t.Fatalf("entries = %+v, %v", entries, err)
	}
	snapshot, err := p.InstallSnapshot(ctx, core.InstallSnapshotArgs{Term: 9})
	if err != nil || snapshot.Term != 9 {
		t.Fatalf("snapshot = %+v, %v", snapshot, err)
	}
	if _, err := connect(t, destination, 0).RequestVote(ctx, core.RequestVoteArgs{}); err != nil {
		t.Fatal(err)
	}
	view := n.Snapshot()
	if view.Stats != (Stats{Sent: 4, Succeeded: 4}) {
		t.Fatalf("stats = %+v", view.Stats)
	}
	for _, row := range view.Links {
		for _, linked := range row {
			if !linked {
				t.Fatal("initial network is not fully connected")
			}
		}
	}
	view.Links[0][1] = false
	if !n.Snapshot().Links[0][1] {
		t.Fatal("snapshot exposes the internal matrix")
	}
}

func TestPayloadIsolation(t *testing.T) {
	n := newNetwork(t)
	source := register(t, n, 0, &handler{})
	var received core.AppendEntriesArgs
	var returned core.AppendEntriesReply
	register(t, n, 1, &handler{
		entries: func(_ context.Context, args core.AppendEntriesArgs) (core.AppendEntriesReply, error) {
			received = args
			args.Entries[0].Command.(command).Data["key"][0] = 'X'
			args.Entries[0].Index = 99
			returned = core.AppendEntriesReply{Term: 5, Success: true}
			return returned, nil
		},
		snapshot: func(_ context.Context, args core.InstallSnapshotArgs) (core.InstallSnapshotReply, error) {
			args.Data[0] = 'X'
			return core.InstallSnapshotReply{Term: args.Term}, nil
		},
	})
	p := connect(t, source, 1)
	args := core.AppendEntriesArgs{Entries: []core.LogEntry{{Index: 1, Command: command{Data: map[string][]byte{"key": []byte("value")}}}}}
	reply, err := p.AppendEntries(testContext(t), args)
	if err != nil {
		t.Fatal(err)
	}
	if args.Entries[0].Index != 1 || string(args.Entries[0].Command.(command).Data["key"]) != "value" {
		t.Fatal("handler mutation leaked through request encoding")
	}
	args.Entries[0].Command.(command).Data["key"][1] = 'Y'
	if string(received.Entries[0].Command.(command).Data["key"]) != "Xalue" {
		t.Fatal("caller mutation leaked into retained request")
	}
	reply.Term = 100
	if returned.Term != 5 {
		t.Fatal("caller reply aliases the handler's reply")
	}
	data := []byte("snapshot")
	if _, err := p.InstallSnapshot(testContext(t), core.InstallSnapshotArgs{Data: data}); err != nil {
		t.Fatal(err)
	}
	if string(data) != "snapshot" {
		t.Fatal("snapshot bytes alias sender")
	}
}

func TestPartitionsBothDirectionsAndRecovery(t *testing.T) {
	n := newNetwork(t)
	a := register(t, n, 0, &handler{})
	b := register(t, n, 1, &handler{})
	c := register(t, n, 2, &handler{})
	links := n.Snapshot().Links
	links[0][1], links[1][0] = false, false
	if err := n.SetLinks(links); err != nil {
		t.Fatal(err)
	}
	ctx := testContext(t)
	for _, p := range []core.Peer{connect(t, a, 1), connect(t, b, 0)} {
		if _, err := p.RequestVote(ctx, core.RequestVoteArgs{}); !errors.Is(err, ErrDisconnected) {
			t.Fatalf("partition error = %v", err)
		}
	}
	if _, err := connect(t, c, 0).RequestVote(ctx, core.RequestVoteArgs{}); err != nil {
		t.Fatalf("unaffected link failed: %v", err)
	}
	links[0][1], links[1][0] = true, true
	if err := n.SetLinks(links); err != nil {
		t.Fatal(err)
	}
	for _, p := range []core.Peer{connect(t, a, 1), connect(t, b, 0)} {
		if _, err := p.RequestVote(ctx, core.RequestVoteArgs{}); err != nil {
			t.Fatalf("recovered link failed: %v", err)
		}
	}
	if got := n.Snapshot().Stats; got != (Stats{Sent: 5, Succeeded: 3, Failed: 2}) {
		t.Fatalf("stats = %+v", got)
	}
}

func TestPartitionDropsInFlightResponse(t *testing.T) {
	n := newNetwork(t)
	source := register(t, n, 0, &handler{})
	entered, release := make(chan struct{}), make(chan struct{})
	var once sync.Once
	unblock := func() { once.Do(func() { close(release) }) }
	t.Cleanup(unblock)
	register(t, n, 1, &handler{vote: func(ctx context.Context, args core.RequestVoteArgs) (core.RequestVoteReply, error) {
		close(entered)
		select {
		case <-release:
			return core.RequestVoteReply{Term: args.Term, VoteGranted: true}, nil
		case <-ctx.Done():
			return core.RequestVoteReply{}, ctx.Err()
		}
	}})
	p := connect(t, source, 1)
	result := make(chan error, 1)
	ctx := testContext(t)
	go func() { _, err := p.RequestVote(ctx, core.RequestVoteArgs{}); result <- err }()
	receive(t, entered)
	links := n.Snapshot().Links
	links[0][1], links[1][0] = false, false
	if err := n.SetLinks(links); err != nil {
		t.Fatal(err)
	}
	unblock()
	assertDelivery(t, receive(t, result), ErrDisconnected, OutcomeUnknown)
	if got := n.Snapshot().Stats; got != (Stats{Sent: 1, Failed: 1}) {
		t.Fatalf("stats = %+v", got)
	}
}

func TestValidationAndUndeliverableRequests(t *testing.T) {
	n := newNetwork(t)
	for _, id := range []core.NodeID{-1, core.NodeCount} {
		if _, err := n.Register(id, &handler{}); !errors.Is(err, ErrInvalidNode) {
			t.Fatalf("Register(%d) = %v", id, err)
		}
	}
	if _, err := n.Register(0, nil); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("nil handler = %v", err)
	}
	source := register(t, n, 0, &handler{})
	if _, err := n.Register(0, &handler{}); !errors.Is(err, ErrRegistered) {
		t.Fatalf("duplicate registration = %v", err)
	}
	if _, err := source.Peer(core.NodeCount); !errors.Is(err, ErrInvalidNode) {
		t.Fatalf("invalid destination = %v", err)
	}
	initial := n.Snapshot().Links
	invalid := initial
	invalid[0][1] = false
	if err := n.SetLinks(invalid); !errors.Is(err, ErrInvalidLinks) {
		t.Fatalf("asymmetric matrix = %v", err)
	}
	invalid = initial
	invalid[0][0] = false
	if err := n.SetLinks(invalid); !errors.Is(err, ErrInvalidLinks) {
		t.Fatalf("false diagonal = %v", err)
	}
	if !reflect.DeepEqual(n.Snapshot().Links, initial) {
		t.Fatal("invalid matrix changed topology")
	}
	p := connect(t, source, 1)
	if _, err := p.RequestVote(testContext(t), core.RequestVoteArgs{}); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("unregistered destination = %v", err)
	}
	called := false
	register(t, n, 1, &handler{entries: func(context.Context, core.AppendEntriesArgs) (core.AppendEntriesReply, error) {
		called = true
		return core.AppendEntriesReply{}, nil
	}})
	type unregistered struct{ Data string }
	if _, err := p.AppendEntries(testContext(t), core.AppendEntriesArgs{Entries: []core.LogEntry{{Command: unregistered{Data: "x"}}}}); err == nil {
		t.Fatal("unregistered command reached dispatch")
	}
	if called {
		t.Fatal("handler ran for an unencodable request")
	}
	if got := n.Snapshot().Stats; got != (Stats{Sent: 2, Failed: 2}) {
		t.Fatalf("stats = %+v", got)
	}
}

func TestConcurrentCallsAndTopologyChanges(t *testing.T) {
	n := newNetwork(t)
	endpoints := [core.NodeCount]*Endpoint{}
	for id := range endpoints {
		endpoints[id] = register(t, n, core.NodeID(id), &handler{})
	}
	ctx := testContext(t)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for worker := 0; worker < 8; worker++ {
		p := connect(t, endpoints[worker%core.NodeCount], core.NodeID((worker+1)%core.NodeCount))
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			for range 50 {
				if _, err := p.RequestVote(ctx, core.RequestVoteArgs{Term: 1}); err != nil && !errors.Is(err, ErrDisconnected) {
					t.Errorf("concurrent call: %v", err)
					return
				}
			}
		}()
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		<-start
		for i := 0; i < 100; i++ {
			links := n.Snapshot().Links
			links[0][1], links[1][0] = i%2 == 0, i%2 == 0
			if err := n.SetLinks(links); err != nil {
				t.Error(err)
				return
			}
		}
	}()
	close(start)
	wg.Wait()
	stats := n.Snapshot().Stats
	if stats.Sent != 400 || stats.Succeeded+stats.Failed != stats.Sent {
		t.Fatalf("concurrent counters = %+v", stats)
	}
}
