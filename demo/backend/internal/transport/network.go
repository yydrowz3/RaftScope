// Package transport provides a three-node, partitionable in-memory RPC network.
// Every request and reply crosses a gob copy boundary.
package transport

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"kvserver-demo/internal/codec"
	"kvserver-demo/internal/core"
)

const NodeCount = 3

type Matrix [NodeCount][NodeCount]bool

var (
	ErrInvalidNode  = errors.New("invalid node ID")
	ErrInvalidLinks = errors.New("links must be symmetric with a true diagonal")
	ErrRegistered   = errors.New("node is already registered")
	ErrUnavailable  = errors.New("node instance is unavailable")
	ErrDisconnected = errors.New("nodes are disconnected")
)

type Stats struct {
	Sent      uint64
	Succeeded uint64
	Failed    uint64
}

type Snapshot struct {
	Links Matrix
	Stats Stats
}

type Network struct {
	mu    sync.Mutex
	nodes [NodeCount]*Endpoint
	links Matrix
	stats Stats
}

// Endpoint is one registration, not just a reusable numeric node ID.
// Peers bind their source Endpoint; each call captures its destination.
type Endpoint struct {
	network *Network
	id      core.NodeID
	handler core.Peer
}

type peer struct {
	source *Endpoint
	to     core.NodeID
}

var _ core.Peer = (*peer)(nil)

func New() *Network {
	n := &Network{}
	for i := range n.links {
		for j := range n.links[i] {
			n.links[i][j] = true
		}
	}
	return n
}

func validID(id core.NodeID) bool { return id >= 0 && id < NodeCount }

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
	if n.nodes[id] != nil {
		return nil, ErrRegistered
	}
	e := &Endpoint{network: n, id: id, handler: handler}
	n.nodes[id] = e
	return e, nil
}

func (e *Endpoint) Unregister() {
	n := e.network
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.nodes[e.id] == e {
		n.nodes[e.id] = nil
	}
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
	n.links = links
	n.mu.Unlock()
	return nil
}

// Snapshot returns values only, without exposing registry or matrix aliases.
func (n *Network) Snapshot() Snapshot {
	n.mu.Lock()
	defer n.mu.Unlock()
	return Snapshot{Links: n.links, Stats: n.stats}
}

// route is the request/response delivery boundary. expected == nil selects the
// current destination; otherwise it rejects responses from a replaced endpoint.
func (n *Network) route(p *peer, expected *Endpoint) (*Endpoint, error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	destination := n.nodes[p.to]
	if n.nodes[p.source.id] != p.source || destination == nil || (expected != nil && destination != expected) {
		return nil, ErrUnavailable
	}
	if !n.links[p.source.id][p.to] {
		return nil, ErrDisconnected
	}
	return destination, nil
}

func call[A, R any](ctx context.Context, p *peer, args A, invoke func(core.Peer, context.Context, A) (R, error)) (reply R, err error) {
	n := p.source.network
	n.mu.Lock()
	n.stats.Sent++
	n.mu.Unlock()
	defer func() {
		n.mu.Lock()
		defer n.mu.Unlock()
		if err == nil {
			n.stats.Succeeded++
		} else {
			n.stats.Failed++
		}
	}()
	if err = ctx.Err(); err != nil {
		return reply, err
	}
	copiedArgs, err := codec.Clone(args)
	if err != nil {
		return reply, fmt.Errorf("encode request: %w", err)
	}
	destination, err := n.route(p, nil)
	if err != nil {
		return reply, err
	}
	if err = ctx.Err(); err != nil {
		return reply, err
	}
	handledReply, err := invoke(destination.handler, ctx, copiedArgs)
	if err != nil {
		return reply, fmt.Errorf("handle RPC: %w", err)
	}
	copiedReply, err := codec.Clone(handledReply)
	if err != nil {
		return reply, fmt.Errorf("encode response: %w", err)
	}
	if _, err = n.route(p, destination); err != nil {
		return reply, err
	}
	if err = ctx.Err(); err != nil {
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
