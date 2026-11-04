package admission

import (
	"context"
	"sync"
	"testing"
	"time"

	"kvserver-demo/internal/cluster"
	"kvserver-demo/internal/kv"
)

func TestRateAndConcurrentBudget(t *testing.T) {
	now := time.Now()
	g := New(func() time.Time { return now })
	ctx := context.Background()
	for range Burst {
		release, code := g.Acquire(ctx)
		if code != kv.OK {
			t.Fatal(code)
		}
		release()
		release()
	}
	if _, code := g.Acquire(ctx); code != RateLimited {
		t.Fatal(code)
	}
	now = now.Add(199 * time.Millisecond)
	if _, code := g.Acquire(ctx); code != RateLimited {
		t.Fatal(code)
	}
	now = now.Add(time.Millisecond)
	release, code := g.Acquire(ctx)
	if code != kv.OK {
		t.Fatal(code)
	}
	release()
	var releases []func()
	for range MaxInFlight {
		now = now.Add(time.Second)
		release, code := g.Acquire(ctx)
		if code != kv.OK {
			t.Fatal(code)
		}
		releases = append(releases, release)
	}
	now = now.Add(time.Hour)
	if _, code := g.Acquire(ctx); code != kv.CapacityExceeded {
		t.Fatal(code)
	}
	for _, release := range releases {
		release()
	}
	if g.Active() != 0 {
		t.Fatal(g.Active())
	}
	g.Close()
	if _, code := g.Acquire(ctx); code != kv.Code("TIMEOUT") {
		t.Fatal(code)
	}
}

type blocked struct{ started chan struct{} }

func (b blocked) State() cluster.State { return cluster.State{ClusterID: "test"} }
func (b blocked) Execute(ctx context.Context, c kv.Command) cluster.Outcome {
	b.started <- struct{}{}
	<-ctx.Done()
	return cluster.Outcome{Result: kv.Result{Code: kv.Code("TIMEOUT")}}
}
func TestSharedExecutorCancellation(t *testing.T) {
	b := blocked{started: make(chan struct{}, Burst)}
	e := NewExecutor(b, nil)
	ctx, cancel := context.WithCancel(context.Background())
	var wg sync.WaitGroup
	// Both HTTP and internal callers use this same instance and consume one budget.
	for range Burst {
		wg.Add(1)
		go func() { defer wg.Done(); e.Execute(ctx, kv.Command{Operation: kv.Get, Key: "a"}) }()
	}
	for range Burst {
		<-b.started
	}
	if got := e.Execute(ctx, kv.Command{Operation: kv.Get, Key: "a"}); got.Result.Code != RateLimited {
		t.Fatal(got)
	}
	if e.Active() != Burst {
		t.Fatal(e.Active())
	}
	cancel()
	wg.Wait()
	if e.Active() != 0 {
		t.Fatal(e.Active())
	}
}
