// Package node owns one Raft/RSM/KV incarnation and its registration.
package node

import (
	"context"
	"errors"
	"math/rand"
	"sync"

	"kvserver-demo/internal/core"
	"kvserver-demo/internal/kv"
	"kvserver-demo/internal/raft"
	"kvserver-demo/internal/rsm"
	"kvserver-demo/internal/transport"
)

var ErrStopped = errors.New("node stopped")

type Config struct {
	ID      core.NodeID
	Storage core.Storage
	Network *transport.Network
	Random  *rand.Rand
}
type Stats struct {
	Stopped        bool
	ActiveRequests int
	RaftTasks      int
	RSM            rsm.Stats
}
type Node struct {
	mu       sync.Mutex
	stopped  bool
	active   int
	requests sync.WaitGroup
	stop     sync.Once
	rf       *raft.Raft
	rm       *rsm.RSM
	endpoint *transport.Endpoint
}

func New(cfg Config) (*Node, error) {
	if cfg.Network == nil {
		return nil, errors.New("node requires a network")
	}
	apply := make(chan core.ApplyMsg)
	rf, err := raft.New(raft.Config{ID: cfg.ID, Storage: cfg.Storage, ApplyCh: apply, Random: cfg.Random})
	if err != nil {
		return nil, err
	}
	initial := rf.InitialSnapshot()
	endpoint, err := cfg.Network.Register(cfg.ID, rf)
	if err != nil {
		rf.Stop()
		return nil, err
	}
	rm, err := rsm.New(rsm.Config{InstanceID: endpoint.InstanceID(), Consensus: rf, Machine: kv.New(), ApplyCh: apply, Recovery: rsm.Recovery{Index: initial.Index, Term: initial.Term, Snapshot: initial.Snapshot}, Snapshots: rf, SnapshotBytes: rsm.DefaultSnapshotBytes})
	if err != nil {
		endpoint.Unregister()
		rf.Stop()
		return nil, err
	}
	n := &Node{rf: rf, rm: rm, endpoint: endpoint}
	var peers [core.NodeCount]core.Peer
	for id := range peers {
		peers[id], err = endpoint.Peer(core.NodeID(id))
		if err != nil {
			n.Stop()
			return nil, err
		}
	}
	if err := rf.Run(peers, endpoint.InstanceID()); err != nil {
		n.Stop()
		return nil, err
	}
	return n, nil
}
func (n *Node) Stop() {
	n.stop.Do(func() {
		n.mu.Lock()
		n.stopped = true
		n.mu.Unlock()
		n.endpoint.Unregister()
		n.rm.Stop()
		n.rf.Stop()
		n.requests.Wait()
	})
}
func (n *Node) Stopped() bool               { n.mu.Lock(); defer n.mu.Unlock(); return n.stopped }
func (n *Node) InstanceID() core.InstanceID { return n.endpoint.InstanceID() }
func (n *Node) Submit(ctx context.Context, command kv.Command) (kv.Result, error) {
	n.mu.Lock()
	if n.stopped {
		n.mu.Unlock()
		return kv.Result{}, &rsm.SubmitError{Cause: ErrStopped}
	}
	n.requests.Add(1)
	n.active++
	n.mu.Unlock()
	defer func() { n.mu.Lock(); n.active--; n.mu.Unlock(); n.requests.Done() }()
	value, err := n.rm.Submit(ctx, command)
	if err != nil {
		return kv.Result{}, err
	}
	result, ok := value.(kv.Result)
	if !ok {
		return kv.Result{}, &rsm.SubmitError{Accepted: true, Cause: rsm.ErrInternal}
	}
	return result, nil
}
func (n *Node) State() core.NodeState {
	index, view := n.rm.View()
	state := n.rf.State()
	state.LastApplied = index
	state.KV = view
	state.Running = state.Running && !n.Stopped() && n.rm.Err() == nil
	return state
}
func (n *Node) Stats() Stats {
	n.mu.Lock()
	stopped, active := n.stopped, n.active
	n.mu.Unlock()
	return Stats{Stopped: stopped, ActiveRequests: active, RSM: n.rm.Stats(), RaftTasks: n.rf.ActiveTasks()}
}
func (n *Node) Err() error {
	if err := n.rm.Err(); err != nil {
		return err
	}
	return n.rf.Err()
}
func (n *Node) Events() <-chan raft.Event { return n.rf.Events() }
