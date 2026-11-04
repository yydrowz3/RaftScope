// Package raft extracts the election, replication and snapshot algorithms from
// src/raft1/raft.go and src/raft1/helper.go in this repository (MIT 6.5840 labs).
// The demo replaces course RPC/persistence/test helpers with core interfaces
// and adds cancellable, bounded workers. The course sources remain unchanged.
package raft

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"math/rand"
	"sync"
	"sync/atomic"
	"time"

	"kvserver-demo/internal/core"
)

const (
	MaxRetainedEntries = 1024
	HeartbeatInterval  = 150 * time.Millisecond
	ElectionMin        = 400 * time.Millisecond
	ElectionMax        = 700 * time.Millisecond
	rpcTimeout         = 300 * time.Millisecond
)

var (
	ErrStopped    = errors.New("raft is stopped")
	ErrNotRunning = errors.New("raft is not running")
	ErrInvalidRPC = errors.New("invalid raft RPC")
)

type Config struct {
	ID      core.NodeID
	Storage core.Storage
	ApplyCh chan<- core.ApplyMsg
	// Random is exclusively owned by Raft after New; nil uses production randomness.
	Random *rand.Rand
}

type EventKind string

const (
	RoleChanged       EventKind = "role-changed"
	LogAppended       EventKind = "log-appended"
	Committed         EventKind = "committed"
	Applied           EventKind = "applied"
	SnapshotCreated   EventKind = "snapshot-created"
	SnapshotInstalled EventKind = "snapshot-installed"
)

type Event struct {
	NodeID     core.NodeID
	InstanceID core.InstanceID
	Kind       EventKind
	Term       int
	Index      int
}

type Recovery struct {
	Index    int
	Term     int
	Snapshot []byte
}

type Raft struct {
	mu          sync.Mutex
	id          core.NodeID
	instanceID  core.InstanceID
	store       core.Storage
	applyCh     chan<- core.ApplyMsg
	random      *rand.Rand
	peers       [core.NodeCount]core.Peer
	ctx         context.Context
	cancel      context.CancelFunc
	wg          sync.WaitGroup
	activeTasks atomic.Int32
	closeEvents sync.Once
	running     bool
	stopped     bool
	fatalErr    error

	term             int
	votedFor         int
	role             core.Role
	log              []core.LogEntry // log[0] retains the snapshot boundary, without a command.
	snapshot         []byte
	initial          Recovery // Captured from one Storage.Load before any worker starts.
	commitIndex      int
	delivered        int
	lastApplied      int // Acknowledged by the state machine, not channel delivery.
	nextIndex        [core.NodeCount]int
	matchIndex       [core.NodeCount]int
	applyCond        *sync.Cond
	pendingSnapshot  *core.ApplyMsg
	electionDeadline time.Time
	nextHeartbeat    time.Time
	votes            [core.NodeCount]bool
	voteWake         [core.NodeCount]chan struct{}
	replicateWake    [core.NodeCount]chan struct{}
	events           chan Event
	droppedEvents    uint64
}

var _ core.Peer = (*Raft)(nil)
var _ core.ReadOnlyNode = (*Raft)(nil)

// New restores one paired state/snapshot without starting tasks. Restore the
// application's InitialSnapshot, register this handler, then call Run with the
// registration's peers and fresh instance ID. Command types must be registered
// with codec during process initialization, before restoring logs.
func New(cfg Config) (*Raft, error) {
	if cfg.ID < 0 || cfg.ID >= core.NodeCount || cfg.Storage == nil {
		return nil, errors.New("raft needs a valid node ID and storage")
	}
	random := cfg.Random
	if random == nil {
		random = rand.New(rand.NewSource(rand.Int63()))
	}
	ctx, cancel := context.WithCancel(context.Background())
	r := &Raft{id: cfg.ID, store: cfg.Storage, applyCh: cfg.ApplyCh, random: random,
		ctx: ctx, cancel: cancel, votedFor: -1, role: core.Follower,
		log: []core.LogEntry{{Index: 0, Term: 0}}, events: make(chan Event, 128)}
	r.applyCond = sync.NewCond(&r.mu)
	state, snapshot := cfg.Storage.Load()
	if err := r.restore(state, snapshot); err != nil {
		cancel()
		return nil, err
	}
	r.initial = Recovery{Index: r.base(), Term: r.log[0].Term, Snapshot: bytes.Clone(r.snapshot)}
	r.commitIndex, r.delivered, r.lastApplied = r.base(), r.base(), r.base()
	for id := range core.NodeCount {
		r.voteWake[id] = make(chan struct{}, 1)
		r.replicateWake[id] = make(chan struct{}, 1)
	}
	return r, nil
}

func (r *Raft) InitialSnapshot() Recovery {
	return Recovery{Index: r.initial.Index, Term: r.initial.Term, Snapshot: bytes.Clone(r.initial.Snapshot)}
}

func (r *Raft) Run(peers [core.NodeCount]core.Peer, instanceID core.InstanceID) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.stopped {
		return ErrStopped
	}
	if r.running || instanceID == "" {
		return errors.New("raft Run needs a fresh instance and may run only once")
	}
	for id, p := range peers {
		if id != int(r.id) && p == nil {
			return errors.New("raft requires both remote peers")
		}
	}
	r.peers, r.instanceID, r.running = peers, instanceID, true
	r.resetElectionLocked()
	r.wg.Add(2 + 2*(core.NodeCount-1))
	r.activeTasks.Store(2 + 2*(core.NodeCount-1))
	go r.ticker()
	go r.applier()
	for id := range core.NodeCount {
		if id == int(r.id) {
			continue
		}
		go r.voteWorker(id)
		go r.replicationWorker(id)
	}
	return nil
}

// Stop cancels RPCs and timers and joins every worker. It never closes ApplyCh:
// the application owns that channel and may close it only after Stop returns.
func (r *Raft) Stop() {
	r.mu.Lock()
	r.stopped = true
	r.cancel()
	r.applyCond.Broadcast()
	r.mu.Unlock()
	r.wg.Wait()
	r.closeEvents.Do(func() { close(r.events) })
}

func (r *Raft) Err() error            { r.mu.Lock(); defer r.mu.Unlock(); return r.fatalErr }
func (r *Raft) Events() <-chan Event  { return r.events }
func (r *Raft) DroppedEvents() uint64 { r.mu.Lock(); defer r.mu.Unlock(); return r.droppedEvents }
func (r *Raft) GetState() (int, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.term, r.running && !r.stopped && r.role == core.Leader
}

// State copies summaries while locked, and never exposes command references.
// The node/RSM layer adds the actual KV view to this consensus observation.
func (r *Raft) State() core.NodeState {
	r.mu.Lock()
	defer r.mu.Unlock()
	stateBytes, snapshotBytes := r.store.Sizes()
	logs := make([]core.LogSummary, 0, min(100, len(r.log)-1))
	for _, entry := range r.log[max(1, len(r.log)-100):] {
		summary := fmt.Sprintf("command %T", entry.Command)
		if entry.Internal {
			summary = "leader no-op"
		}
		logs = append(logs, core.LogSummary{Index: entry.Index, Term: entry.Term, Internal: entry.Internal, Summary: summary})
	}
	return core.NodeState{ID: r.id, InstanceID: r.instanceID, Running: r.running && !r.stopped,
		Role: r.role, Term: r.term, FirstLogIndex: r.base() + 1, LastLogIndex: r.last(),
		CommitIndex: r.commitIndex, LastApplied: r.lastApplied, SnapshotIndex: r.base(),
		SnapshotTerm: r.log[0].Term, StateBytes: stateBytes, SnapshotBytes: snapshotBytes,
		Logs: logs, KV: make(map[string]core.VersionedValue)}
}

func (r *Raft) base() int            { return r.log[0].Index }
func (r *Raft) last() int            { return r.log[len(r.log)-1].Index }
func (r *Raft) termAt(index int) int { return r.log[index-r.base()].Term }
func wake(ch chan struct{}) {
	select {
	case ch <- struct{}{}:
	default:
	}
}
func (r *Raft) emitLocked(kind EventKind, index int) {
	if r.stopped {
		return
	}
	e := Event{NodeID: r.id, InstanceID: r.instanceID, Kind: kind, Term: r.term, Index: index}
	select {
	case r.events <- e:
	default:
		r.droppedEvents++
	}
}
func (r *Raft) checkLocked(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if r.stopped {
		return ErrStopped
	}
	if !r.running {
		return ErrNotRunning
	}
	return nil
}
func (r *Raft) resetElectionLocked() {
	r.electionDeadline = time.Now().Add(ElectionMin + time.Duration(r.random.Int63n(int64(ElectionMax-ElectionMin))))
}
func (r *Raft) followerLocked(term int) error {
	changed := r.role != core.Follower || term > r.term
	if term > r.term {
		r.term, r.votedFor = term, -1
		if err := r.persistLocked(); err != nil {
			return err
		}
	}
	r.role = core.Follower
	if changed {
		r.emitLocked(RoleChanged, r.commitIndex)
	}
	return nil
}
func (r *Raft) campaignLocked() {
	r.term++
	r.role, r.votedFor = core.Candidate, int(r.id)
	r.votes = [core.NodeCount]bool{}
	r.votes[r.id] = true
	r.resetElectionLocked()
	if r.persistLocked() != nil {
		return
	}
	r.emitLocked(RoleChanged, r.commitIndex)
	for id := range core.NodeCount {
		if id != int(r.id) {
			wake(r.voteWake[id])
		}
	}
}
func (r *Raft) leaderLocked() {
	r.role = core.Leader
	for id := range core.NodeCount {
		r.nextIndex[id] = r.last() + 1
		r.matchIndex[id] = 0
	}
	r.matchIndex[r.id] = r.last()
	// The no-op follows the same capacity rule as every other proposal.
	if len(r.log)-1 < MaxRetainedEntries {
		r.log = append(r.log, core.LogEntry{Index: r.last() + 1, Term: r.term, Internal: true})
		if r.persistLocked() != nil {
			return
		}
		r.matchIndex[r.id] = r.last()
		r.emitLocked(LogAppended, r.last())
	}
	r.emitLocked(RoleChanged, r.commitIndex)
	r.heartbeatLocked()
}
func (r *Raft) heartbeatLocked() {
	r.nextHeartbeat = time.Now().Add(HeartbeatInterval)
	for id := range core.NodeCount {
		if id != int(r.id) {
			wake(r.replicateWake[id])
		}
	}
}
func (r *Raft) ticker() {
	defer r.workerDone()
	tick := time.NewTicker(10 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-r.ctx.Done():
			return
		case now := <-tick.C:
			r.mu.Lock()
			if !r.stopped {
				if r.role == core.Leader {
					if !now.Before(r.nextHeartbeat) {
						r.heartbeatLocked()
					}
				} else if !now.Before(r.electionDeadline) {
					r.campaignLocked()
				}
			}
			r.mu.Unlock()
		}
	}
}

// ActiveTasks counts owned ticker, vote, replication and apply workers. Stop
// joins them; callers can verify a retired incarnation has no remaining work.
func (r *Raft) ActiveTasks() int { return int(r.activeTasks.Load()) }
func (r *Raft) workerDone()      { r.activeTasks.Add(-1); r.wg.Done() }
