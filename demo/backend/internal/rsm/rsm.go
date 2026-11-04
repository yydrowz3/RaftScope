// Package rsm extracts submit/wait/apply coordination from src/kvraft1/rsm.
// Waiters are registered by request identity before Start, avoiding a result
// cache or a race when application completes before Start returns.
package rsm

import (
	"context"
	"errors"
	"fmt"
	"math"
	"sync"
	"sync/atomic"
	"time"

	"kvserver-demo/internal/codec"
	"kvserver-demo/internal/core"
	"kvserver-demo/internal/raft"
)

const MaxPending = 16

var (
	ErrStopped        = errors.New("rsm stopped")
	ErrLeadershipLost = errors.New("rsm leadership changed")
	ErrSuperseded     = errors.New("rsm proposal replaced")
	ErrInternal       = errors.New("rsm internal error")
)

type Consensus interface {
	Start(context.Context, any) (int, int, error)
	GetState() (int, bool)
	AckApplied(int) error
}
type Op struct {
	InstanceID core.InstanceID
	Sequence   uint64
	Request    any
}

func init() { codec.RegisterCommand(Op{}) }

// Accepted distinguishes a failed pre-proposal attempt from one that could
// still be committed after cancellation, leadership change or a lost result.
type SubmitError struct {
	Accepted bool
	Cause    error
}

func (e *SubmitError) Error() string { return e.Cause.Error() }
func (e *SubmitError) Unwrap() error { return e.Cause }
func MayHaveExecuted(err error) bool { var e *SubmitError; return errors.As(err, &e) && e.Accepted }

type Config struct {
	InstanceID    core.InstanceID
	Consensus     Consensus
	Machine       core.StateMachine
	ApplyCh       <-chan core.ApplyMsg
	Recovery      Recovery
	Snapshots     Snapshotter
	SnapshotBytes int
}
type completion struct {
	index, term int
	op          Op
	value       any
	err         error
}
type waiter struct {
	op          Op
	index, term int
	ready       bool
	result      chan completion
}
type Stats struct {
	Waiters, ActiveTasks, ActiveSubmits, LastApplied int
	Stopped                                          bool
	SnapshotsCreated, SnapshotsInstalled             uint64
}
type RSM struct {
	mu                                   sync.Mutex
	instance                             core.InstanceID
	rf                                   Consensus
	machine                              core.StateMachine
	applyCh                              <-chan core.ApplyMsg
	ctx                                  context.Context
	cancel                               context.CancelFunc
	workers, submits                     sync.WaitGroup
	tasks                                atomic.Int32
	activeSubmits                        int
	stopped                              bool
	fatal                                error
	next                                 uint64
	lastApplied                          int
	waiters                              map[uint64]*waiter
	byIndex                              map[int]*waiter
	lastTerm                             int
	snapshots                            Snapshotter
	snapshotBytes                        int
	snapshotsCreated, snapshotsInstalled uint64
}

func New(cfg Config) (*RSM, error) {
	if cfg.InstanceID == "" || cfg.Consensus == nil || cfg.Machine == nil || cfg.ApplyCh == nil {
		return nil, errors.New("rsm requires an instance, consensus, machine and apply channel")
	}
	ctx, cancel := context.WithCancel(context.Background())
	r := &RSM{instance: cfg.InstanceID, rf: cfg.Consensus, machine: cfg.Machine, applyCh: cfg.ApplyCh, ctx: ctx, cancel: cancel, waiters: make(map[uint64]*waiter), byIndex: make(map[int]*waiter)}
	if cfg.SnapshotBytes < 0 || (cfg.SnapshotBytes > 0 && cfg.Snapshots == nil) {
		cancel()
		return nil, errors.New("invalid snapshot configuration")
	}
	r.snapshots, r.snapshotBytes = cfg.Snapshots, cfg.SnapshotBytes
	if err := r.restoreInitial(cfg.Recovery); err != nil {
		cancel()
		return nil, err
	}
	r.workers.Add(2)
	r.tasks.Store(2)
	go r.reader()
	go r.watchLeadership()
	return r, nil
}
func (r *RSM) Stats() Stats {
	r.mu.Lock()
	defer r.mu.Unlock()
	return Stats{Waiters: len(r.waiters), ActiveTasks: int(r.tasks.Load()), ActiveSubmits: r.activeSubmits, LastApplied: r.lastApplied, Stopped: r.stopped, SnapshotsCreated: r.snapshotsCreated, SnapshotsInstalled: r.snapshotsInstalled}
}
func (r *RSM) Err() error { r.mu.Lock(); defer r.mu.Unlock(); return r.fatal }
func (r *RSM) View() (int, map[string]core.VersionedValue) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.lastApplied, r.machine.View()
}

func (r *RSM) Stop() {
	r.mu.Lock()
	r.stopped = true
	r.cancel()
	for _, w := range r.waiters {
		r.notifyLocked(w, completion{err: ErrStopped})
	}
	r.mu.Unlock()
	r.workers.Wait()
	r.submits.Wait()
}
func (r *RSM) notifyLocked(w *waiter, c completion) {
	if r.waiters[w.op.Sequence] != w {
		return
	}
	delete(r.waiters, w.op.Sequence)
	if r.byIndex[w.index] == w {
		delete(r.byIndex, w.index)
	}
	select {
	case w.result <- c:
	default:
	}
}
func (r *RSM) failLocked(err error) {
	r.fatal = fmt.Errorf("%w: %v", ErrInternal, err)
	r.stopped = true
	r.cancel()
	for _, w := range r.waiters {
		r.notifyLocked(w, completion{err: r.fatal})
	}
}

func (r *RSM) Submit(ctx context.Context, request any) (any, error) {
	r.mu.Lock()
	if err := ctx.Err(); err != nil {
		r.mu.Unlock()
		return nil, &SubmitError{Cause: err}
	}
	if r.stopped {
		cause := r.fatal
		if cause == nil {
			cause = ErrStopped
		}
		r.mu.Unlock()
		return nil, &SubmitError{Cause: cause}
	}
	if len(r.waiters) >= MaxPending || r.next == math.MaxUint64 {
		r.mu.Unlock()
		return nil, &SubmitError{Cause: raft.ErrCapacity}
	}
	r.next++
	w := &waiter{op: Op{InstanceID: r.instance, Sequence: r.next, Request: request}, result: make(chan completion, 1)}
	r.waiters[w.op.Sequence] = w
	r.submits.Add(1)
	r.activeSubmits++
	r.mu.Unlock()
	defer func() {
		r.mu.Lock()
		if r.waiters[w.op.Sequence] == w {
			delete(r.waiters, w.op.Sequence)
			if r.byIndex[w.index] == w {
				delete(r.byIndex, w.index)
			}
		}
		r.activeSubmits--
		r.mu.Unlock()
		r.submits.Done()
	}()
	index, term, err := r.rf.Start(ctx, w.op)
	if err != nil {
		return nil, &SubmitError{Cause: err}
	}
	r.mu.Lock()
	if r.waiters[w.op.Sequence] == w {
		w.index, w.term, w.ready = index, term, true
		if previous := r.byIndex[index]; previous != nil && previous != w {
			r.notifyLocked(previous, completion{err: ErrSuperseded})
		}
		r.byIndex[index] = w
		if r.lastApplied >= index {
			r.notifyLocked(w, completion{err: ErrSuperseded})
		}
	}
	r.mu.Unlock()
	select {
	case result := <-w.result:
		if result.err != nil {
			return nil, &SubmitError{Accepted: true, Cause: result.err}
		}
		if result.index != index || result.term != term || result.op.InstanceID != w.op.InstanceID || result.op.Sequence != w.op.Sequence {
			return nil, &SubmitError{Accepted: true, Cause: ErrSuperseded}
		}
		return result.value, nil
	case <-ctx.Done():
		return nil, &SubmitError{Accepted: true, Cause: ctx.Err()}
	case <-r.ctx.Done():
		r.mu.Lock()
		cause := r.fatal
		if cause == nil {
			cause = ErrStopped
		}
		r.mu.Unlock()
		return nil, &SubmitError{Accepted: true, Cause: cause}
	}
}

func (r *RSM) watchLeadership() {
	defer r.workers.Done()
	defer r.tasks.Add(-1)
	tick := time.NewTicker(10 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-r.ctx.Done():
			return
		case <-tick.C:
			term, leader := r.rf.GetState()
			r.mu.Lock()
			for _, w := range r.waiters {
				if w.ready && (!leader || w.term != term) {
					r.notifyLocked(w, completion{err: ErrLeadershipLost})
				}
			}
			r.mu.Unlock()
		}
	}
}
func (r *RSM) reader() {
	defer r.workers.Done()
	defer r.tasks.Add(-1)
	for {
		select {
		case <-r.ctx.Done():
			return
		case msg, ok := <-r.applyCh:
			if !ok {
				r.mu.Lock()
				if !r.stopped {
					r.failLocked(errors.New("apply channel closed while running"))
				}
				r.mu.Unlock()
				return
			}
			r.process(msg)
		}
	}
}
func (r *RSM) process(msg core.ApplyMsg) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.stopped {
		return
	}
	if msg.SnapshotValid {
		if msg.CommandValid {
			r.failLocked(errors.New("snapshot marked as command"))
			return
		}
		if err := r.installLocked(msg); err != nil {
			r.failLocked(err)
		}
		return
	}
	if !msg.CommandValid || msg.CommandIndex != r.lastApplied+1 {
		r.failLocked(errors.New("non-contiguous or invalid apply message"))
		return
	}
	var op Op
	var value any
	if !msg.Internal {
		var ok bool
		op, ok = msg.Command.(Op)
		if !ok || op.InstanceID == "" || op.Sequence == 0 {
			r.failLocked(errors.New("unknown replicated command"))
			return
		}
		var err error
		value, err = r.machine.Apply(op.Request)
		if err != nil {
			r.failLocked(err)
			return
		}
	}
	if err := r.rf.AckApplied(msg.CommandIndex); err != nil {
		r.failLocked(err)
		return
	}
	r.lastApplied, r.lastTerm = msg.CommandIndex, msg.CommandTerm
	if err := r.maybeSnapshotLocked(); err != nil {
		r.failLocked(err)
		return
	}
	if w := r.byIndex[msg.CommandIndex]; w != nil && (msg.Internal || op.InstanceID != w.op.InstanceID || op.Sequence != w.op.Sequence) {
		r.notifyLocked(w, completion{err: ErrSuperseded})
	}
	if !msg.Internal && op.InstanceID == r.instance {
		if w := r.waiters[op.Sequence]; w != nil {
			r.notifyLocked(w, completion{index: msg.CommandIndex, term: msg.CommandTerm, op: op, value: value})
		}
	}
}
