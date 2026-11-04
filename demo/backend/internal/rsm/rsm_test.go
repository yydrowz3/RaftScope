package rsm

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"kvserver-demo/internal/core"
	"kvserver-demo/internal/kv"
	"kvserver-demo/internal/raft"
)

type started struct {
	op    Op
	index int
}
type fakeConsensus struct {
	term   atomic.Int64
	leader atomic.Bool
	ack    atomic.Int64
	start  func(context.Context, any) (int, int, error)
}

func (f *fakeConsensus) Start(ctx context.Context, op any) (int, int, error) { return f.start(ctx, op) }
func (f *fakeConsensus) GetState() (int, bool)                               { return int(f.term.Load()), f.leader.Load() }
func (f *fakeConsensus) AckApplied(index int) error                          { f.ack.Store(int64(index)); return nil }
func fixture(t *testing.T, fn func(context.Context, any) (int, int, error)) (*RSM, *fakeConsensus, chan core.ApplyMsg) {
	t.Helper()
	f := &fakeConsensus{start: fn}
	f.term.Store(1)
	f.leader.Store(true)
	ch := make(chan core.ApplyMsg)
	r, err := New(Config{InstanceID: "current-instance", Consensus: f, Machine: kv.New(), ApplyCh: ch})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(r.Stop)
	return r, f, ch
}
func await(t *testing.T, description string, condition func() bool) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	tick := time.NewTicker(time.Millisecond)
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
func receive[T any](t *testing.T, ch <-chan T) T {
	t.Helper()
	select {
	case value := <-ch:
		return value
	case <-time.After(2 * time.Second):
		t.Fatal("test barrier deadline")
		var zero T
		return zero
	}
}
func send(t *testing.T, ch chan<- core.ApplyMsg, msg core.ApplyMsg) {
	t.Helper()
	select {
	case ch <- msg:
	case <-time.After(2 * time.Second):
		t.Fatal("apply delivery deadline")
	}
}
func ready(t *testing.T, r *RSM, index int) {
	t.Helper()
	await(t, "waiter registered by index", func() bool { r.mu.Lock(); defer r.mu.Unlock(); return r.byIndex[index] != nil })
}
func submitAsync(r *RSM, ctx context.Context, request any) <-chan error {
	done := make(chan error, 1)
	go func() { _, err := r.Submit(ctx, request); done <- err }()
	return done
}
func TestConcurrentSubmitAndApplyBeforeStartReturns(t *testing.T) {
	var serial sync.Mutex
	var index int
	var ch chan core.ApplyMsg
	var f *fakeConsensus
	r, rf, apply := fixture(t, func(ctx context.Context, value any) (int, int, error) {
		serial.Lock()
		defer serial.Unlock()
		index++
		current := index
		select {
		case ch <- core.ApplyMsg{CommandValid: true, Command: value, CommandIndex: current, CommandTerm: 1}:
		case <-ctx.Done():
			return -1, 1, ctx.Err()
		}
		// A real fast applier may finish before the proposing goroutine resumes.
		await(t, "fast application before Start returns", func() bool { return f.ack.Load() >= int64(current) })
		return current, 1, nil
	})
	ch, f = apply, rf
	const requests = 12
	var wg sync.WaitGroup
	var success atomic.Int32
	for range requests {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			value, err := r.Submit(ctx, kv.Command{Operation: kv.Put, Key: "key"})
			if err != nil {
				t.Error(err)
				return
			}
			if value.(kv.Result).Code == kv.OK {
				success.Add(1)
			}
		}()
	}
	wg.Wait()
	if success.Load() != 1 {
		t.Fatalf("successful conditional creates=%d", success.Load())
	}
	if stats := r.Stats(); stats.LastApplied != requests || stats.Waiters != 0 || stats.ActiveSubmits != 0 {
		t.Fatalf("leaked request state: %+v", stats)
	}
}
func TestWaitersReleaseOnCancelDeadlineTermAndStop(t *testing.T) {
	for _, mode := range []string{"cancel", "deadline", "term", "stop"} {
		t.Run(mode, func(t *testing.T) {
			calls := make(chan started, 1)
			r, f, _ := fixture(t, func(_ context.Context, value any) (int, int, error) {
				calls <- started{value.(Op), 1}
				return 1, 1, nil
			})
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if mode == "deadline" {
				ctx, cancel = context.WithTimeout(context.Background(), 80*time.Millisecond)
				defer cancel()
			}
			done := submitAsync(r, ctx, kv.Command{Operation: kv.Put, Key: "key"})
			receive(t, calls)
			ready(t, r, 1)
			switch mode {
			case "cancel":
				cancel()
			case "term":
				f.term.Store(2)
				f.leader.Store(false)
			case "stop":
				r.Stop()
			}
			err := receive(t, done)
			if err == nil || !MayHaveExecuted(err) {
				t.Fatalf("accepted failure lost uncertainty: %v", err)
			}
			if mode == "cancel" && !errors.Is(err, context.Canceled) {
				t.Fatal(err)
			}
			if mode == "deadline" && !errors.Is(err, context.DeadlineExceeded) {
				t.Fatal(err)
			}
			if mode == "term" && !errors.Is(err, ErrLeadershipLost) {
				t.Fatal(err)
			}
			if stats := r.Stats(); stats.Waiters != 0 || stats.ActiveSubmits != 0 {
				t.Fatalf("leaked waiters: %+v", stats)
			}
			r.Stop()
			if stats := r.Stats(); stats.ActiveTasks != 0 {
				t.Fatal(stats)
			}
		})
	}
}
func TestRequestIdentityIndexAndTermValidation(t *testing.T) {
	for _, mode := range []string{"old-instance", "other-request", "wrong-term", "internal"} {
		t.Run(mode, func(t *testing.T) {
			calls := make(chan started, 1)
			r, _, ch := fixture(t, func(_ context.Context, value any) (int, int, error) {
				calls <- started{value.(Op), 1}
				return 1, 1, nil
			})
			done := submitAsync(r, context.Background(), kv.Command{Operation: kv.Put, Key: "ours"})
			call := receive(t, calls)
			ready(t, r, 1)
			op := call.op
			term := 1
			switch mode {
			case "old-instance":
				op.InstanceID = "old-instance"
			case "other-request":
				op.Sequence++
			case "wrong-term":
				term = 2
			}
			send(t, ch, core.ApplyMsg{CommandValid: true, Command: op, CommandIndex: 1, CommandTerm: term, Internal: mode == "internal"})
			err := receive(t, done)
			if !errors.Is(err, ErrSuperseded) || !MayHaveExecuted(err) {
				t.Fatalf("mismatched success: %v", err)
			}
			if mode == "internal" {
				_, view := r.View()
				if len(view) != 0 {
					t.Fatal("internal no-op invoked machine")
				}
			}
		})
	}
}
func TestNoopDoesNotWakeUnrelatedWaiter(t *testing.T) {
	calls := make(chan started, 1)
	r, _, ch := fixture(t, func(_ context.Context, value any) (int, int, error) {
		calls <- started{value.(Op), 2}
		return 2, 1, nil
	})
	done := submitAsync(r, context.Background(), kv.Command{Operation: kv.Get, Key: "missing"})
	call := receive(t, calls)
	ready(t, r, 2)
	send(t, ch, core.ApplyMsg{CommandValid: true, CommandIndex: 1, CommandTerm: 1, Internal: true})
	await(t, "internal index applied", func() bool { return r.Stats().LastApplied == 1 })
	select {
	case err := <-done:
		t.Fatalf("no-op released unrelated request: %v", err)
	default:
	}
	send(t, ch, core.ApplyMsg{CommandValid: true, Command: call.op, CommandIndex: 2, CommandTerm: 1})
	if err := receive(t, done); err != nil {
		t.Fatal(err)
	}
}
func TestUnknownAndNoncontiguousMessagesFailWithoutUnlockPanic(t *testing.T) {
	for _, msg := range []core.ApplyMsg{
		{CommandValid: true, Command: "unknown", CommandIndex: 1, CommandTerm: 1},
		{CommandValid: true, Command: Op{InstanceID: "x", Sequence: 1, Request: kv.Command{Operation: kv.Get, Key: "k"}}, CommandIndex: 2, CommandTerm: 1},
	} {
		calls := make(chan started, 1)
		r, _, ch := fixture(t, func(_ context.Context, value any) (int, int, error) {
			calls <- started{value.(Op), 1}
			return 1, 1, nil
		})
		done := submitAsync(r, context.Background(), kv.Command{Operation: kv.Get, Key: "key"})
		receive(t, calls)
		ready(t, r, 1)
		send(t, ch, msg)
		if err := receive(t, done); !errors.Is(err, ErrInternal) {
			t.Fatalf("internal corruption not reported: %v", err)
		}
		if !errors.Is(r.Err(), ErrInternal) || r.Stats().LastApplied != 0 {
			t.Fatal("unknown message skipped a log index")
		}
		r.Stop()
	}
}
func TestPreProposalFailuresAndPendingBound(t *testing.T) {
	r, _, _ := fixture(t, func(context.Context, any) (int, int, error) { return -1, 1, raft.ErrNotLeader })
	if _, err := r.Submit(context.Background(), kv.Command{}); !errors.Is(err, raft.ErrNotLeader) || MayHaveExecuted(err) {
		t.Fatalf("rejected request classified accepted: %v", err)
	}
	calls := make(chan started, MaxPending)
	var next atomic.Int32
	blocked, _, _ := fixture(t, func(_ context.Context, value any) (int, int, error) {
		index := int(next.Add(1))
		calls <- started{value.(Op), index}
		return index, 1, nil
	})
	outcomes := make([]<-chan error, 0, MaxPending)
	for i := range MaxPending {
		outcomes = append(outcomes, submitAsync(blocked, context.Background(), kv.Command{Operation: kv.Get, Key: fmt.Sprint(i)}))
		call := receive(t, calls)
		ready(t, blocked, call.index)
	}
	if _, err := blocked.Submit(context.Background(), kv.Command{}); !errors.Is(err, raft.ErrCapacity) || MayHaveExecuted(err) {
		t.Fatalf("pending cap=%v", err)
	}
	blocked.Stop()
	for _, outcome := range outcomes {
		if err := receive(t, outcome); err == nil {
			t.Fatal("stopped request succeeded")
		}
	}
	if stats := blocked.Stats(); stats.Waiters != 0 || stats.ActiveTasks != 0 || stats.ActiveSubmits != 0 {
		t.Fatal(stats)
	}
}
