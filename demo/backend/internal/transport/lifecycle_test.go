package transport

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"kvserver-demo/internal/codec"
	"kvserver-demo/internal/core"
)

var rpcCalls = []struct {
	name string
	call func(context.Context, core.Peer) error
}{
	{"vote", func(ctx context.Context, p core.Peer) error {
		_, err := p.RequestVote(ctx, core.RequestVoteArgs{})
		return err
	}},
	{"entries", func(ctx context.Context, p core.Peer) error {
		_, err := p.AppendEntries(ctx, core.AppendEntriesArgs{})
		return err
	}},
	{"snapshot", func(ctx context.Context, p core.Peer) error {
		_, err := p.InstallSnapshot(ctx, core.InstallSnapshotArgs{})
		return err
	}},
}

func newNetwork(t *testing.T) *Network {
	t.Helper()
	n := New()
	t.Cleanup(n.Close)
	return n
}

func controlledHandler(wait func(context.Context) error) *handler {
	return &handler{
		vote: func(ctx context.Context, _ core.RequestVoteArgs) (core.RequestVoteReply, error) {
			return core.RequestVoteReply{Term: 99, VoteGranted: true}, wait(ctx)
		},
		entries: func(ctx context.Context, _ core.AppendEntriesArgs) (core.AppendEntriesReply, error) {
			return core.AppendEntriesReply{Term: 99, Success: true}, wait(ctx)
		},
		snapshot: func(ctx context.Context, _ core.InstallSnapshotArgs) (core.InstallSnapshotReply, error) {
			return core.InstallSnapshotReply{Term: 99}, wait(ctx)
		},
	}
}

func assertDelivery(t *testing.T, err, cause error, delivery Delivery) {
	t.Helper()
	var callErr *CallError
	if !errors.As(err, &callErr) || callErr.Delivery != delivery || !errors.Is(err, cause) {
		t.Fatalf("error = %v; want delivery=%d, cause=%v", err, delivery, cause)
	}
	if IsNotDelivered(fmt.Errorf("wrapped: %w", err)) != (delivery == NotDelivered) {
		t.Fatalf("incorrect retry classification: %v", err)
	}
}

func TestCancellationBeforeDispatch(t *testing.T) {
	n := newNetwork(t)
	source := register(t, n, 0, &handler{})
	calls := 0
	register(t, n, 1, controlledHandler(func(context.Context) error {
		calls++
		return nil
	}))
	p := connect(t, source, 1)
	cancelled, cancel := context.WithCancel(testContext(t))
	cancel()
	expired, stop := context.WithDeadline(testContext(t), time.Now().Add(-time.Second))
	defer stop()
	for _, rpc := range rpcCalls {
		assertDelivery(t, rpc.call(cancelled, p), context.Canceled, NotDelivered)
		assertDelivery(t, rpc.call(expired, p), context.DeadlineExceeded, NotDelivered)
	}
	if calls != 0 || n.Snapshot().InFlight != 0 {
		t.Fatalf("cancelled requests reached dispatch: calls=%d, snapshot=%+v", calls, n.Snapshot())
	}
	if IsNotDelivered(errors.New("unclassified failure")) || IsNotDelivered(nil) {
		t.Fatal("unclassified errors must not imply safe retries")
	}
}

func TestCancellationDuringRPC(t *testing.T) {
	for _, rpc := range rpcCalls {
		t.Run(rpc.name, func(t *testing.T) {
			n := newNetwork(t)
			source := register(t, n, 0, &handler{})
			entered, exited := make(chan struct{}), make(chan struct{})
			register(t, n, 1, controlledHandler(func(ctx context.Context) error {
				close(entered)
				<-ctx.Done()
				close(exited)
				return ctx.Err()
			}))
			ctx, cancel := context.WithCancel(testContext(t))
			defer cancel()
			p := connect(t, source, 1)
			result := make(chan error, 1)
			go func() { result <- rpc.call(ctx, p) }()
			receive(t, entered)
			if n.Snapshot().InFlight != 1 {
				t.Fatal("active call not tracked")
			}
			cancel()
			assertDelivery(t, receive(t, result), context.Canceled, OutcomeUnknown)
			receive(t, exited)
			if n.Snapshot().InFlight != 0 {
				t.Fatal("cancelled call was not released")
			}
		})
	}
}

func TestDeadlineReachesHandlerAndDiscardsLateSuccess(t *testing.T) {
	n := newNetwork(t)
	source := register(t, n, 0, &handler{})
	ctx, cancel := context.WithTimeout(testContext(t), time.Second)
	defer cancel()
	deadline, _ := ctx.Deadline()
	entered := make(chan struct{})
	register(t, n, 1, controlledHandler(func(ctx context.Context) error {
		if got, ok := ctx.Deadline(); !ok || got != deadline {
			t.Errorf("handler deadline = %v, %v; want %v", got, ok, deadline)
		}
		close(entered)
		<-ctx.Done()
		return nil // A late success must not escape the cancelled call.
	}))
	p := connect(t, source, 1)
	result := make(chan error, 1)
	go func() { _, err := p.RequestVote(ctx, core.RequestVoteArgs{}); result <- err }()
	receive(t, entered)
	assertDelivery(t, receive(t, result), context.DeadlineExceeded, OutcomeUnknown)
}

func TestUnregisterCancelsIncomingAndOutgoingAndJoinsCleanup(t *testing.T) {
	for _, stopSource := range []bool{false, true} {
		t.Run(fmt.Sprintf("stop-source=%v", stopSource), func(t *testing.T) {
			n := newNetwork(t)
			source := register(t, n, 0, &handler{})
			entered, cancelled := make(chan struct{}), make(chan struct{})
			release := make(chan struct{})
			var once sync.Once
			unblock := func() { once.Do(func() { close(release) }) }
			destination := register(t, n, 1, controlledHandler(func(ctx context.Context) error {
				close(entered)
				<-ctx.Done()
				close(cancelled)
				<-release // Controlled finite cleanup after observing cancellation.
				return nil
			}))
			t.Cleanup(unblock)
			p := connect(t, source, 1)
			result := make(chan error, 1)
			ctx := testContext(t)
			go func() { _, err := p.RequestVote(ctx, core.RequestVoteArgs{}); result <- err }()
			receive(t, entered)
			endpoint := destination
			if stopSource {
				endpoint = source
			}
			stopped := make(chan struct{})
			go func() { endpoint.Unregister(); close(stopped) }()
			receive(t, cancelled)
			select {
			case <-stopped:
				t.Fatal("Unregister returned before handler cleanup")
			default:
			}
			_, err := p.RequestVote(ctx, core.RequestVoteArgs{})
			assertDelivery(t, err, ErrUnavailable, NotDelivered)
			unblock()
			receive(t, stopped)
			assertDelivery(t, receive(t, result), ErrUnavailable, OutcomeUnknown)
			if got := n.Snapshot(); got.InFlight != 0 || got.Stats != (Stats{Sent: 2, Failed: 2}) {
				t.Fatalf("unregister left work: %+v", got)
			}
		})
	}
}

func TestRestartRejectsLateResponseAndStaleUnregister(t *testing.T) {
	n := newNetwork(t)
	source := register(t, n, 0, &handler{})
	entered, cancelled, release := make(chan struct{}), make(chan struct{}), make(chan struct{})
	var once sync.Once
	unblock := func() { once.Do(func() { close(release) }) }
	old := register(t, n, 1, controlledHandler(func(ctx context.Context) error {
		close(entered)
		<-ctx.Done()
		close(cancelled)
		<-release
		return nil
	}))
	t.Cleanup(unblock)
	p := connect(t, source, 1)
	type result struct {
		reply core.RequestVoteReply
		err   error
	}
	outcome := make(chan result, 1)
	ctx := testContext(t)
	go func() { reply, err := p.RequestVote(ctx, core.RequestVoteArgs{}); outcome <- result{reply, err} }()
	receive(t, entered)
	stopped := make(chan struct{})
	go func() { old.Unregister(); close(stopped) }()
	receive(t, cancelled)
	var newCalls atomic.Int32
	current := register(t, n, 1, &handler{vote: func(context.Context, core.RequestVoteArgs) (core.RequestVoteReply, error) {
		newCalls.Add(1)
		return core.RequestVoteReply{Term: 2, VoteGranted: true}, nil
	}})
	if old.InstanceID() == "" || current.InstanceID() == old.InstanceID() || current.InstanceID() == source.InstanceID() {
		t.Fatal("registration did not create a fresh instance ID")
	}
	// New calls can discover the replacement, while the old call stays captured.
	if reply, err := p.RequestVote(ctx, core.RequestVoteArgs{}); err != nil || reply.Term != 2 {
		t.Fatalf("new instance did not respond: %+v, %v", reply, err)
	}
	unblock()
	receive(t, stopped)
	late := receive(t, outcome)
	assertDelivery(t, late.err, ErrUnavailable, OutcomeUnknown)
	if late.reply != (core.RequestVoteReply{}) || newCalls.Load() != 1 {
		t.Fatalf("old request crossed restart: reply=%+v, new calls=%d", late.reply, newCalls.Load())
	}
	old.Unregister() // A stale handle cannot remove the current registration.
	if _, err := p.RequestVote(ctx, core.RequestVoteArgs{}); err != nil {
		t.Fatalf("stale unregister removed replacement: %v", err)
	}
}

func TestOldSourcePeerCannotUseNewSourceIncarnation(t *testing.T) {
	n := newNetwork(t)
	old := register(t, n, 0, &handler{})
	register(t, n, 1, &handler{})
	stale := connect(t, old, 1)
	old.Unregister()
	current := register(t, n, 0, &handler{})
	old.Unregister()
	_, err := stale.RequestVote(testContext(t), core.RequestVoteArgs{})
	assertDelivery(t, err, ErrUnavailable, NotDelivered)
	if _, err := connect(t, current, 1).RequestVote(testContext(t), core.RequestVoteArgs{}); err != nil {
		t.Fatal(err)
	}
	if old.InstanceID() == current.InstanceID() {
		t.Fatal("restarted source reused instance ID")
	}
}

func TestCloseCancelsAndJoinsAllCalls(t *testing.T) {
	const count = 6
	n := newNetwork(t)
	entered, cancelled := make(chan struct{}, count), make(chan struct{}, count)
	release := make(chan struct{})
	var once sync.Once
	unblock := func() { once.Do(func() { close(release) }) }
	endpoints := [core.NodeCount]*Endpoint{}
	for id := range endpoints {
		endpoints[id] = register(t, n, core.NodeID(id), controlledHandler(func(ctx context.Context) error {
			entered <- struct{}{}
			<-ctx.Done()
			cancelled <- struct{}{}
			<-release
			return nil
		}))
	}
	t.Cleanup(unblock)
	results := make(chan error, count)
	for i := 0; i < count; i++ {
		p := connect(t, endpoints[i%core.NodeCount], core.NodeID((i+1)%core.NodeCount))
		go func() { results <- rpcCalls[i%len(rpcCalls)].call(context.Background(), p) }()
	}
	for range count {
		receive(t, entered)
	}
	closed := make(chan struct{}, 3)
	for range 3 {
		go func() { n.Close(); closed <- struct{}{} }()
	}
	for range count {
		receive(t, cancelled)
	}
	select {
	case <-closed:
		t.Fatal("Close returned before handlers finished cleanup")
	default:
	}
	if got := n.Snapshot(); !got.Closed || got.InFlight != count {
		t.Fatalf("closing snapshot = %+v", got)
	}
	if _, err := n.Register(0, &handler{}); !errors.Is(err, ErrClosed) {
		t.Fatalf("Register after Close = %v", err)
	}
	if err := n.SetLinks(n.Snapshot().Links); !errors.Is(err, ErrClosed) {
		t.Fatalf("SetLinks after Close = %v", err)
	}
	_, err := connect(t, endpoints[0], 1).RequestVote(testContext(t), core.RequestVoteArgs{})
	assertDelivery(t, err, ErrClosed, NotDelivered)
	unblock()
	for range 3 {
		receive(t, closed)
	}
	for range count {
		assertDelivery(t, receive(t, results), ErrClosed, OutcomeUnknown)
	}
	n.Close()
	if got := n.Snapshot(); got.InFlight != 0 || got.Stats != (Stats{Sent: count + 1, Failed: count + 1}) {
		t.Fatalf("closed network retained calls: %+v", got)
	}
}

func TestHandlerFailureDoesNotProveNonDelivery(t *testing.T) {
	n := newNetwork(t)
	source := register(t, n, 0, &handler{})
	cause := errors.New("handler failed after dispatch")
	register(t, n, 1, controlledHandler(func(context.Context) error {
		return &CallError{Delivery: NotDelivered, Cause: cause}
	}))
	for _, rpc := range rpcCalls {
		assertDelivery(t, rpc.call(testContext(t), connect(t, source, 1)), cause, OutcomeUnknown)
	}
}

func TestCloseRacesCallsAndRegistration(t *testing.T) {
	n := newNetwork(t)
	entered := make(chan struct{})
	var once sync.Once
	h := controlledHandler(func(context.Context) error {
		once.Do(func() { close(entered) })
		return nil
	})
	source := register(t, n, 0, h)
	register(t, n, 1, h)
	ctx := testContext(t)
	p := connect(t, source, 1)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for range 6 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			for range 50 {
				if _, err := p.RequestVote(ctx, core.RequestVoteArgs{}); err != nil && !errors.Is(err, ErrClosed) {
					t.Errorf("call raced Close: %v", err)
					return
				}
			}
		}()
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		<-start
		for range 50 {
			e, err := n.Register(2, h)
			if errors.Is(err, ErrClosed) {
				return
			}
			if err != nil {
				t.Error(err)
				return
			}
			e.Unregister()
		}
	}()
	close(start)
	receive(t, entered)
	n.Close()
	done := make(chan struct{})
	go func() { wg.Wait(); close(done) }()
	receive(t, done)
	if got := n.Snapshot(); got.InFlight != 0 || got.Stats.Sent != 300 || got.Stats.Succeeded+got.Stats.Failed != 300 {
		t.Fatalf("racing calls were not accounted for: %+v", got)
	}
}

// A finite serialization barrier lets a target restart before dispatch, not
// just while its handler is running. The codec remains synchronous and owned
// by the caller; release is always supplied by the test's cleanup.
type gatedCommand struct {
	Entered chan struct{}
	Release <-chan struct{}
}

func (c gatedCommand) GobEncode() ([]byte, error) {
	close(c.Entered)
	<-c.Release
	return []byte("command"), nil
}

func (*gatedCommand) GobDecode([]byte) error { return nil }

func init() { codec.RegisterCommand(gatedCommand{}) }

func TestRestartDuringEncodingDoesNotRetargetPendingRequest(t *testing.T) {
	n := newNetwork(t)
	source := register(t, n, 0, &handler{})
	var oldCalls, newCalls atomic.Int32
	old := register(t, n, 1, controlledHandler(func(context.Context) error {
		oldCalls.Add(1)
		return nil
	}))
	entered, release := make(chan struct{}), make(chan struct{})
	var once sync.Once
	unblock := func() { once.Do(func() { close(release) }) }
	t.Cleanup(unblock)
	p := connect(t, source, 1)
	args := core.AppendEntriesArgs{Entries: []core.LogEntry{{Command: gatedCommand{Entered: entered, Release: release}}}}
	result := make(chan error, 1)
	ctx := testContext(t)
	go func() { _, err := p.AppendEntries(ctx, args); result <- err }()
	receive(t, entered)
	stopped := make(chan struct{})
	go func() { old.Unregister(); close(stopped) }()
	receive(t, old.ctx.Done())
	register(t, n, 1, controlledHandler(func(context.Context) error {
		newCalls.Add(1)
		return nil
	}))
	unblock()
	assertDelivery(t, receive(t, result), ErrUnavailable, NotDelivered)
	receive(t, stopped)
	if oldCalls.Load() != 0 || newCalls.Load() != 0 {
		t.Fatal("pending request was dispatched across the restart")
	}
	if _, err := p.AppendEntries(ctx, core.AppendEntriesArgs{}); err != nil || newCalls.Load() != 1 {
		t.Fatalf("new call failed to reach replacement: %v, calls=%d", err, newCalls.Load())
	}
}

func TestSelfCallUnregister(t *testing.T) {
	n := newNetwork(t)
	entered := make(chan struct{})
	e := register(t, n, 0, controlledHandler(func(ctx context.Context) error {
		close(entered)
		<-ctx.Done()
		return ctx.Err()
	}))
	p := connect(t, e, 0)
	result := make(chan error, 1)
	ctx := testContext(t)
	go func() { _, err := p.RequestVote(ctx, core.RequestVoteArgs{}); result <- err }()
	receive(t, entered)
	stopped := make(chan struct{})
	go func() { e.Unregister(); close(stopped) }()
	receive(t, stopped)
	assertDelivery(t, receive(t, result), ErrUnavailable, OutcomeUnknown)
	if n.Snapshot().InFlight != 0 {
		t.Fatal("self call was not released")
	}
}
