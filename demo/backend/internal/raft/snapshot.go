package raft

import (
	"bytes"
	"context"
	"errors"

	"kvserver-demo/internal/core"
)

var ErrInvalidSnapshot = errors.New("invalid snapshot boundary")

// Snapshot compacts only a prefix the state machine has actually acknowledged.
// The boundary entry keeps its global index and term, never its old command.
func (r *Raft) Snapshot(index int, data []byte) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.stopped {
		return ErrStopped
	}
	if index <= r.base() {
		return nil
	}
	if index > r.lastApplied || index > r.commitIndex || index > r.last() {
		return ErrInvalidSnapshot
	}
	term := r.termAt(index)
	suffix := r.log[index-r.base()+1:]
	retained := make([]core.LogEntry, len(suffix)+1)
	retained[0] = core.LogEntry{Index: index, Term: term}
	copy(retained[1:], suffix)
	r.log, r.snapshot = retained, bytes.Clone(data)
	if err := r.persistLocked(); err != nil {
		return err
	}
	r.emitLocked(SnapshotCreated, index)
	if r.role == core.Leader {
		for id := range core.NodeCount {
			if id != int(r.id) {
				wake(r.replicateWake[id])
			}
		}
	}
	return nil
}

func (r *Raft) InstallSnapshot(ctx context.Context, args core.InstallSnapshotArgs) (core.InstallSnapshotReply, error) {
	if args.Term < 0 || args.LeaderID < 0 || args.LeaderID >= core.NodeCount || args.LastIncludedIndex < 0 || args.LastIncludedTerm < 0 || args.LastIncludedTerm > args.Term || (args.LastIncludedIndex > 0 && args.LastIncludedTerm == 0) || (args.LastIncludedIndex == 0 && args.LastIncludedTerm != 0) {
		return core.InstallSnapshotReply{}, ErrInvalidRPC
	}
	owned := bytes.Clone(args.Data)
	r.mu.Lock()
	defer r.mu.Unlock()
	reply := core.InstallSnapshotReply{Term: r.term}
	if err := r.checkLocked(ctx); err != nil {
		return reply, err
	}
	if args.Term < r.term {
		return reply, nil
	}
	if err := r.followerLocked(args.Term); err != nil {
		return reply, err
	}
	r.resetElectionLocked()
	reply.Term = r.term
	index, term := args.LastIncludedIndex, args.LastIncludedTerm
	// Delivered commands are already queued ahead of any new snapshot. Do not
	// enqueue an older snapshot after them, even if the machine has not acked.
	if index <= r.base() || index <= r.delivered {
		return reply, nil
	}
	var suffix []core.LogEntry
	if index <= r.last() && r.termAt(index) == term {
		suffix = r.log[index-r.base()+1:]
	} else if index <= r.commitIndex {
		return reply, ErrInvalidSnapshot
	}
	retained := make([]core.LogEntry, len(suffix)+1)
	retained[0] = core.LogEntry{Index: index, Term: term}
	copy(retained[1:], suffix)
	r.log, r.snapshot = retained, owned
	if err := r.persistLocked(); err != nil {
		return reply, err
	}
	r.commitIndex = max(r.commitIndex, index)
	r.delivered = index
	r.pendingSnapshot = &core.ApplyMsg{SnapshotValid: true, SnapshotIndex: index, SnapshotTerm: term, Snapshot: bytes.Clone(owned)}
	r.emitLocked(SnapshotInstalled, index)
	r.applyCond.Broadcast()
	return reply, nil
}
