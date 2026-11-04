// Package transport provides a five-node, partitionable in-memory RPC network.
// Every request and reply crosses a gob copy boundary.
package transport

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"sync"

	"kvserver-demo/internal/codec"
	"kvserver-demo/internal/core"
)

type Matrix [core.NodeCount][core.NodeCount]bool

var (
	ErrInvalidNode  = errors.New("invalid node ID")
	ErrInvalidLinks = errors.New("links must be symmetric with a true diagonal")
	ErrRegistered   = errors.New("node is already registered")
	ErrUnavailable  = errors.New("node instance is unavailable")
	ErrDisconnected = errors.New("nodes are disconnected")
	ErrClosed       = errors.New("network is closed")
)

type Stats struct {
	Sent      uint64
	Succeeded uint64
	Failed    uint64
}

type Snapshot struct {
	Links    Matrix
	Stats    Stats
	InFlight int
	Closed   bool
}

type Network struct {
	mu       sync.Mutex
	nodes    [core.NodeCount]*Endpoint
	links    Matrix
	stats    Stats
	ctx      context.Context
	cancel   context.CancelCauseFunc
	closed   bool
	inFlight int
	calls    sync.WaitGroup
}

// Endpoint is one registration, not just a reusable numeric node ID.
// Peers bind their source Endpoint; each call captures its destination.
type Endpoint struct {
	network    *Network
	id         core.NodeID
	handler    core.Peer
	instanceID core.InstanceID
	ctx        context.Context
	cancel     context.CancelCauseFunc
	calls      sync.WaitGroup
}

type peer struct {
	source *Endpoint
	to     core.NodeID
}

var _ core.Peer = (*peer)(nil)

func New() *Network {
	ctx, cancel := context.WithCancelCause(context.Background())
	n := &Network{ctx: ctx, cancel: cancel}
	for i := range n.links {
		for j := range n.links[i] {
			n.links[i][j] = true
		}
	}
	return n
}

func validID(id core.NodeID) bool { return id >= 0 && id < core.NodeCount }

// Register rejects replacement of a running endpoint. Handlers must honor the
// supplied context and own all arguments after dispatch. No network lock is
// held while invoking them. A handler must not mutate its reply after returning
// until the call completes, so the reply can safely be encoded.
func (n *Network) Register(id core.NodeID, handler core.Peer) (*Endpoint, error) {
	if !validID(id) {
		return nil, ErrInvalidNode
	}
	if handler == nil {
		return nil, fmt.Errorf("%w: nil handler", ErrUnavailable)
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.closed {
		return nil, ErrClosed
	}
	if n.nodes[id] != nil {
		return nil, ErrRegistered
	}
	ctx, cancel := context.WithCancelCause(n.ctx)
	e := &Endpoint{network: n, id: id, handler: handler, instanceID: core.InstanceID(rand.Text()), ctx: ctx, cancel: cancel}
	n.nodes[id] = e
	return e, nil
}

func (e *Endpoint) InstanceID() core.InstanceID { return e.instanceID }

// Unregister rejects new traffic, cancels both inbound and outbound calls and
// waits for them to finish. Invoke lifecycle operations outside RPC handlers.
// An old handle cannot unregister a newer instance with the same numeric ID.
func (e *Endpoint) Unregister() {
	n := e.network
	n.mu.Lock()
	if n.nodes[e.id] == e {
		n.nodes[e.id] = nil
		e.cancel(ErrUnavailable)
	}
	n.mu.Unlock()
	e.calls.Wait()
}

// Close is safe to call repeatedly or concurrently. All Add operations are
// serialized with closed under mu, so no call can join after waiting begins.
// Like Unregister, Close must not run inside one of its own RPC handlers.
func (n *Network) Close() {
	n.mu.Lock()
	if !n.closed {
		n.closed = true
		n.cancel(ErrClosed)
		n.nodes = [core.NodeCount]*Endpoint{}
	}
	n.mu.Unlock()
	n.calls.Wait()
}

// Peer may be constructed before the destination has been registered.
func (e *Endpoint) Peer(to core.NodeID) (core.Peer, error) {
	if !validID(to) {
		return nil, ErrInvalidNode
	}
	return &peer{source: e, to: to}, nil
}

func (n *Network) SetLinks(links Matrix) error {
	for i := range links {
		if !links[i][i] {
			return ErrInvalidLinks
		}
		for j := range links[i] {
			if links[i][j] != links[j][i] {
				return ErrInvalidLinks
			}
		}
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.closed {
		return ErrClosed
	}
	n.links = links
	return nil
}

// Snapshot returns values only, without exposing registry or matrix aliases.
func (n *Network) Snapshot() Snapshot {
	n.mu.Lock()
	defer n.mu.Unlock()
	return Snapshot{Links: n.links, Stats: n.stats, InFlight: n.inFlight, Closed: n.closed}
}

// routeLocked selects a target only at call start. Later delivery checks use
// the captured endpoint so requests and responses cannot cross a restart.
func (n *Network) routeLocked(p *peer, expected *Endpoint) (*Endpoint, error) {
	if n.closed {
		return nil, ErrClosed
	}
	destination := n.nodes[p.to]
	if n.nodes[p.source.id] != p.source || destination == nil || (expected != nil && destination != expected) {
		return nil, ErrUnavailable
	}
	if !n.links[p.source.id][p.to] {
		return nil, ErrDisconnected
	}
	return destination, nil
}

func (n *Network) route(p *peer, expected *Endpoint) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	_, err := n.routeLocked(p, expected)
	return err
}

func (n *Network) begin(ctx context.Context, p *peer) (*Endpoint, error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.stats.Sent++
	if err := context.Cause(ctx); err != nil {
		return nil, err
	}
	destination, err := n.routeLocked(p, nil)
	if err != nil {
		return nil, err
	}
	n.calls.Add(1)
	p.source.calls.Add(1)
	if destination != p.source {
		destination.calls.Add(1)
	}
	n.inFlight++
	return destination, nil
}

// forwardCancellation uses context callbacks instead of a waiting goroutine
// per call. Cleanup also joins a callback that has already started.
func forwardCancellation(parent context.Context, cancel context.CancelCauseFunc) func() {
	done := make(chan struct{})
	stop := context.AfterFunc(parent, func() {
		defer close(done)
		cancel(context.Cause(parent))
	})
	if cause := context.Cause(parent); cause != nil {
		cancel(cause)
	}
	return func() {
		if !stop() {
			<-done
		}
	}
}

func call[A, R any](ctx context.Context, p *peer, args A, invoke func(core.Peer, context.Context, A) (R, error)) (reply R, err error) {
	n := p.source.network
	accepted, delivered := false, false
	var destination *Endpoint
	defer func() {
		if err != nil {
			delivery := NotDelivered
			if delivered {
				delivery = OutcomeUnknown
			}
			err = &CallError{Delivery: delivery, Cause: err}
		}
		n.mu.Lock()
		if err == nil {
			n.stats.Succeeded++
		} else {
			n.stats.Failed++
		}
		if accepted {
			n.inFlight--
		}
		n.mu.Unlock()
		if accepted {
			if destination != p.source {
				destination.calls.Done()
			}
			p.source.calls.Done()
			n.calls.Done()
		}
	}()
	if destination, err = n.begin(ctx, p); err != nil {
		return reply, err
	}
	accepted = true
	callCtx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	defer forwardCancellation(p.source.ctx, cancel)()
	defer forwardCancellation(destination.ctx, cancel)()
	if err = context.Cause(callCtx); err != nil {
		return reply, err
	}
	copiedArgs, err := codec.Clone(args)
	if err != nil {
		return reply, fmt.Errorf("encode request: %w", err)
	}
	if err = n.route(p, destination); err != nil {
		return reply, err
	}
	if err = context.Cause(callCtx); err != nil {
		return reply, err
	}
	delivered = true
	handledReply, err := invoke(destination.handler, callCtx, copiedArgs)
	if cause := context.Cause(callCtx); cause != nil {
		return reply, cause
	}
	if err != nil {
		return reply, fmt.Errorf("handle RPC: %w", err)
	}
	copiedReply, err := codec.Clone(handledReply)
	if err != nil {
		return reply, fmt.Errorf("encode response: %w", err)
	}
	if err = n.route(p, destination); err != nil {
		return reply, err
	}
	if err = context.Cause(callCtx); err != nil {
		return reply, err
	}
	return copiedReply, nil
}

func (p *peer) RequestVote(ctx context.Context, args core.RequestVoteArgs) (core.RequestVoteReply, error) {
	return call(ctx, p, args, func(h core.Peer, ctx context.Context, args core.RequestVoteArgs) (core.RequestVoteReply, error) {
		return h.RequestVote(ctx, args)
	})
}

func (p *peer) AppendEntries(ctx context.Context, args core.AppendEntriesArgs) (core.AppendEntriesReply, error) {
	return call(ctx, p, args, func(h core.Peer, ctx context.Context, args core.AppendEntriesArgs) (core.AppendEntriesReply, error) {
		return h.AppendEntries(ctx, args)
	})
}

func (p *peer) InstallSnapshot(ctx context.Context, args core.InstallSnapshotArgs) (core.InstallSnapshotReply, error) {
	return call(ctx, p, args, func(h core.Peer, ctx context.Context, args core.InstallSnapshotArgs) (core.InstallSnapshotReply, error) {
		return h.InstallSnapshot(ctx, args)
	})
}
