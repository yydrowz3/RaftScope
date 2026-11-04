package client

import (
	"context"
	"errors"
	"kvserver-demo/internal/core"
	"kvserver-demo/internal/kv"
	"kvserver-demo/internal/raft"
	"kvserver-demo/internal/rsm"
	"kvserver-demo/internal/transport"
	"sync/atomic"
	"testing"
	"time"
)

type targetFunc func(context.Context, core.NodeID, kv.Command) (kv.Result, error)

func (f targetFunc) Call(ctx context.Context, id core.NodeID, c kv.Command) (kv.Result, error) {
	return f(ctx, id, c)
}
func TestLeaderCacheAndBusinessErrorsAreNotRetried(t *testing.T) {
	var calls atomic.Int32
	c := New(targetFunc(func(_ context.Context, id core.NodeID, command kv.Command) (kv.Result, error) {
		calls.Add(1)
		if id != 2 {
			return kv.Result{}, &rsm.SubmitError{Cause: raft.ErrNotLeader}
		}
		return kv.Result{Code: kv.OK, Value: "v", Version: 1}, nil
	}))
	if got := c.Do(context.Background(), kv.Command{Operation: kv.Get, Key: "k"}); got.Code != kv.OK || c.Leader() != 2 || calls.Load() != 3 {
		t.Fatalf("result=%+v leader=%d calls=%d", got, c.Leader(), calls.Load())
	}
	c.Do(context.Background(), kv.Command{Operation: kv.Get, Key: "k"})
	if calls.Load() != 4 {
		t.Fatal("leader cache unused")
	}
	for _, code := range []kv.Code{kv.NoKey, kv.VersionConflict, kv.CapacityExceeded, kv.InvalidArgument} {
		var count int
		c := New(targetFunc(func(context.Context, core.NodeID, kv.Command) (kv.Result, error) {
			count++
			return kv.Result{Code: code}, nil
		}))
		got := c.Do(context.Background(), kv.Command{Operation: kv.Put, Key: "k"})
		if got.Code != code || count != 1 {
			t.Fatalf("business error retried: %+v count=%d", got, count)
		}
	}
}
func TestWriteUnknownSurvivesRetryConflict(t *testing.T) {
	for _, cause := range []error{
		&rsm.SubmitError{Accepted: true, Cause: context.DeadlineExceeded},
		&transport.CallError{Delivery: transport.OutcomeUnknown, Cause: errors.New("response lost")},
	} {
		calls := 0
		c := New(targetFunc(func(context.Context, core.NodeID, kv.Command) (kv.Result, error) {
			calls++
			if calls == 1 {
				return kv.Result{}, cause
			}
			return kv.Result{Code: kv.VersionConflict}, nil
		}))
		if got := c.Do(context.Background(), kv.Command{Operation: kv.Put, Key: "k"}); got.Code != WriteUnknown || calls != 2 {
			t.Fatalf("uncertainty erased: %+v calls=%d", got, calls)
		}
	}
}
func TestDeadlinesAndDefiniteNonDelivery(t *testing.T) {
	for _, operation := range []kv.Operation{kv.Get, kv.Put} {
		for _, delivered := range []bool{false, true} {
			c := New(targetFunc(func(ctx context.Context, _ core.NodeID, _ kv.Command) (kv.Result, error) {
				deadline, ok := ctx.Deadline()
				if !ok || time.Until(deadline) > AttemptTimeout {
					t.Errorf("attempt deadline missing or too long")
				}
				<-ctx.Done()
				return kv.Result{}, &rsm.SubmitError{Accepted: delivered, Cause: ctx.Err()}
			}))
			parent, cancel := context.WithTimeout(context.Background(), 60*time.Millisecond)
			start := time.Now()
			got := c.Do(parent, kv.Command{Operation: operation, Key: "k"})
			cancel()
			expected := Timeout
			if operation == kv.Put && delivered {
				expected = WriteUnknown
			}
			if got.Code != expected || time.Since(start) > time.Second {
				t.Fatalf("deadline result=%+v expected=%s", got, expected)
			}
		}
	}
	// Every parent without a deadline still receives both configured caps.
	ctx, cancel := context.WithCancel(context.Background())
	c := New(targetFunc(func(single context.Context, _ core.NodeID, _ kv.Command) (kv.Result, error) {
		deadline, _ := single.Deadline()
		if time.Until(deadline) > AttemptTimeout {
			t.Fatal("attempt exceeds one second")
		}
		cancel()
		return kv.Result{}, &rsm.SubmitError{Cause: single.Err()}
	}))
	if got := c.Do(ctx, kv.Command{Operation: kv.Get, Key: "k"}); got.Code != Timeout {
		t.Fatal(got)
	}
}
