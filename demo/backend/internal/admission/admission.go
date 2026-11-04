// Package admission provides the shared KV budget for HTTP and future scenarios.
package admission

import (
	"context"
	"crypto/rand"
	"sync"
	"time"

	"kvserver-demo/internal/cluster"
	"kvserver-demo/internal/core"
	"kvserver-demo/internal/kv"
)

const Rate = 5
const Burst = 10
const MaxInFlight = 16
const RateLimited kv.Code = "RATE_LIMITED"

type Gate struct {
	mu     sync.Mutex
	now    func() time.Time
	last   time.Time
	tokens float64
	active int
	closed bool
}

func New(now func() time.Time) *Gate {
	if now == nil {
		now = time.Now
	}
	return &Gate{now: now, last: now(), tokens: Burst}
}
func (g *Gate) Acquire(ctx context.Context) (func(), kv.Code) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.closed || ctx.Err() != nil {
		return nil, kv.Code("TIMEOUT")
	}
	if g.active >= MaxInFlight {
		return nil, kv.CapacityExceeded
	}
	now := g.now()
	if now.After(g.last) {
		g.tokens = min(float64(Burst), g.tokens+now.Sub(g.last).Seconds()*Rate)
		g.last = now
	}
	if g.tokens < 1 {
		return nil, RateLimited
	}
	g.tokens--
	g.active++
	var once sync.Once
	return func() { once.Do(func() { g.mu.Lock(); g.active--; g.mu.Unlock() }) }, kv.OK
}
func (g *Gate) Close()      { g.mu.Lock(); g.closed = true; g.mu.Unlock() }
func (g *Gate) Active() int { g.mu.Lock(); defer g.mu.Unlock(); return g.active }

type Backend interface {
	Execute(context.Context, kv.Command) cluster.Outcome
	State() cluster.State
}
type Executor struct {
	target Backend
	gate   *Gate
}

func NewExecutor(target Backend, gate *Gate) *Executor {
	if gate == nil {
		gate = New(nil)
	}
	return &Executor{target: target, gate: gate}
}

// Execute is the only business entry used by HTTP. Scenario runners must reuse
// the same Executor, rather than call Cluster.Execute directly.
func (e *Executor) Execute(ctx context.Context, command kv.Command) cluster.Outcome {
	return e.execute(ctx, command, nil)
}
func (e *Executor) Diagnose(ctx context.Context, id core.NodeID, command kv.Command) cluster.Outcome {
	return e.execute(ctx, command, &id)
}
func (e *Executor) execute(ctx context.Context, command kv.Command, diagnostic *core.NodeID) cluster.Outcome {
	start := time.Now()
	reject := func(code kv.Code) cluster.Outcome {
		return cluster.Outcome{ClusterID: e.target.State().ClusterID, RequestID: rand.Text(), Time: start.UTC(), Command: command, Result: kv.Result{Code: code}, Duration: time.Since(start)}
	}
	if guard, ok := e.target.(interface{ CheckOperation(context.Context) kv.Code }); ok {
		if code := guard.CheckOperation(ctx); code != kv.OK {
			return reject(code)
		}
	}
	if code := kv.Validate(command); code != kv.OK {
		return reject(code)
	}
	release, code := e.gate.Acquire(ctx)
	if code != kv.OK {
		return reject(code)
	}
	defer release()
	if diagnostic != nil {
		if target, ok := e.target.(interface {
			ExecuteAt(context.Context, core.NodeID, kv.Command) cluster.Outcome
		}); ok {
			return target.ExecuteAt(ctx, *diagnostic, command)
		}
		return reject(kv.InvalidArgument)
	}
	return e.target.Execute(ctx, command)
}
func (e *Executor) Close()      { e.gate.Close() }
func (e *Executor) Active() int { return e.gate.Active() }
