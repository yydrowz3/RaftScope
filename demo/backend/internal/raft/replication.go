package raft

import (
	"context"
	"errors"
	"fmt"

	"kvserver-demo/internal/codec"
	"kvserver-demo/internal/core"
)

var (
	ErrNotLeader    = errors.New("raft node is not leader")
	ErrCapacity     = errors.New("raft proposal capacity exceeded")
	ErrInvalidApply = errors.New("invalid state machine application index")
)

// Start only accepts a proposal. Its return is neither a commit nor an applied
// result; callers must wait for the matching ApplyMsg through the RSM.
func (r *Raft) Start(ctx context.Context, command any) (int, int, error) {
	owned, err := codec.Clone(core.LogEntry{Command: command})
	if err != nil {
		return -1, 0, fmt.Errorf("copy proposal: %w", err)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.checkLocked(ctx); err != nil {
		return -1, r.term, err
	}
	if r.role != core.Leader {
		return -1, r.term, ErrNotLeader
	}
	if len(r.log)-1 >= MaxRetainedEntries {
		return -1, r.term, ErrCapacity
	}
	index := r.last() + 1
	r.log = append(r.log, core.LogEntry{Index: index, Term: r.term, Command: owned.Command})
	if err := r.persistLocked(); err != nil {
		return -1, r.term, err
	}
	r.matchIndex[r.id] = index
	r.emitLocked(LogAppended, index)
	for id := range NodeCount {
		if id != int(r.id) {
			wake(r.replicateWake[id])
		}
	}
	return index, r.term, nil
}

func (r *Raft) AppendEntries(ctx context.Context, args core.AppendEntriesArgs) (core.AppendEntriesReply, error) {
	if len(args.Entries) > MaxRetainedEntries || args.Term < 0 || args.LeaderID < 0 || args.LeaderID >= NodeCount || args.PrevLogIndex < 0 || args.PrevLogTerm < 0 || args.PrevLogTerm > args.Term || args.LeaderCommit < 0 {
		return core.AppendEntriesReply{}, ErrInvalidRPC
	}
	previousTerm := args.PrevLogTerm
	for i, entry := range args.Entries {
		if entry.Index != args.PrevLogIndex+i+1 || entry.Term <= 0 || entry.Term < previousTerm || entry.Term > args.Term || (entry.Internal && entry.Command != nil) {
			return core.AppendEntriesReply{}, ErrInvalidRPC
		}
		previousTerm = entry.Term
	}
	owned, err := codec.Clone(args)
	if err != nil {
		return core.AppendEntriesReply{}, fmt.Errorf("copy append request: %w", err)
	}
	args = owned
	r.mu.Lock()
	defer r.mu.Unlock()
	reply := core.AppendEntriesReply{Term: r.term, ConflictTerm: -1, ConflictIndex: r.last() + 1}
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
	if args.PrevLogIndex < r.base() {
		reply.ConflictIndex = r.base() + 1
		return reply, nil
	}
	if args.PrevLogIndex > r.last() {
		return reply, nil
	}
	if r.termAt(args.PrevLogIndex) != args.PrevLogTerm {
		reply.ConflictTerm = r.termAt(args.PrevLogIndex)
		reply.ConflictIndex = args.PrevLogIndex
		for reply.ConflictIndex > r.base() && r.termAt(reply.ConflictIndex-1) == reply.ConflictTerm {
			reply.ConflictIndex--
		}
		return reply, nil
	}
	changed := false
	for i, entry := range args.Entries {
		if entry.Index <= r.last() && r.termAt(entry.Index) == entry.Term {
			continue
		}
		if entry.Index <= r.commitIndex {
			return reply, ErrInvalidRPC
		}
		prefix := append([]core.LogEntry(nil), r.log[:entry.Index-r.base()]...)
		r.log = append(prefix, args.Entries[i:]...)
		changed = true
		break
	}
	if changed {
		if err := r.persistLocked(); err != nil {
			return reply, err
		}
		r.emitLocked(LogAppended, r.last())
	}
	// Only the prefix actually proven by this RPC may be committed. A local
	// divergent suffix is not made safe by an empty heartbeat matching earlier.
	if commit := min(args.LeaderCommit, args.PrevLogIndex+len(args.Entries)); commit > r.commitIndex {
		r.commitIndex = commit
		r.emitLocked(Committed, commit)
		r.applyCond.Broadcast()
	}
	reply.Success = true
	return reply, nil
}

func (r *Raft) advanceCommitLocked() {
	for index := r.last(); index > r.commitIndex; index-- {
		if r.termAt(index) != r.term {
			continue
		}
		count := 0
		for _, matched := range r.matchIndex {
			if matched >= index {
				count++
			}
		}
		if count > NodeCount/2 {
			r.commitIndex = index
			r.emitLocked(Committed, index)
			r.applyCond.Broadcast()
			for id := range NodeCount {
				if id != int(r.id) {
					wake(r.replicateWake[id])
				}
			}
			return
		}
	}
}

func (r *Raft) replicationWorker(id int) {
	defer r.wg.Done()
	for {
		select {
		case <-r.ctx.Done():
			return
		case <-r.replicateWake[id]:
			r.replicate(id)
		}
	}
}

func (r *Raft) replicate(id int) {
	for {
		r.mu.Lock()
		if r.stopped || r.role != core.Leader {
			r.mu.Unlock()
			return
		}
		next := r.nextIndex[id]
		if next <= r.base() {
			r.mu.Unlock()
			return
		} // Snapshot path added in 02.3.
		end := min(r.last()+1, next+128)
		args := core.AppendEntriesArgs{Term: r.term, LeaderID: r.id, PrevLogIndex: next - 1, PrevLogTerm: r.termAt(next - 1), LeaderCommit: r.commitIndex,
			Entries: append([]core.LogEntry(nil), r.log[next-r.base():end-r.base()]...)}
		r.mu.Unlock()
		ctx, cancel := context.WithTimeout(r.ctx, rpcTimeout)
		reply, err := r.peers[id].AppendEntries(ctx, args)
		cancel()
		r.mu.Lock()
		if r.stopped {
			r.mu.Unlock()
			return
		}
		if err == nil && reply.Term > r.term {
			_ = r.followerLocked(reply.Term)
			r.mu.Unlock()
			return
		}
		if err != nil || r.role != core.Leader || r.term != args.Term || reply.Term != args.Term {
			r.mu.Unlock()
			return
		}
		if reply.Success {
			matched := args.PrevLogIndex + len(args.Entries)
			r.matchIndex[id] = max(r.matchIndex[id], matched)
			r.nextIndex[id] = max(r.nextIndex[id], matched+1)
			r.advanceCommitLocked()
			behind := r.nextIndex[id] <= r.last()
			r.mu.Unlock()
			if behind {
				continue
			}
			return
		}
		newNext := reply.ConflictIndex
		if reply.ConflictTerm != -1 {
			for index := r.last(); index >= r.base(); index-- {
				if r.termAt(index) == reply.ConflictTerm {
					newNext = index + 1
					break
				}
			}
		}
		newNext = max(1, min(newNext, r.last()+1))
		if newNext == next {
			r.mu.Unlock()
			return
		}
		r.nextIndex[id] = newNext
		r.mu.Unlock()
	}
}

// AckApplied is called only after the ordered state machine finishes a message.
// Delivery to ApplyCh is intentionally not reported as application success.
func (r *Raft) AckApplied(index int) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.stopped {
		return ErrStopped
	}
	if index <= r.lastApplied {
		return nil
	}
	if index > r.delivered || index > r.commitIndex || (index != r.lastApplied+1 && index != r.base()) {
		return ErrInvalidApply
	}
	r.lastApplied = index
	r.emitLocked(Applied, index)
	return nil
}

func (r *Raft) applier() {
	defer r.wg.Done()
	for {
		r.mu.Lock()
		for !r.stopped && r.delivered >= r.commitIndex {
			r.applyCond.Wait()
		}
		if r.stopped {
			r.mu.Unlock()
			return
		}
		index := r.delivered + 1
		entry := r.log[index-r.base()]
		r.delivered = index
		r.mu.Unlock()
		owned, err := codec.Clone(entry)
		if err != nil {
			r.mu.Lock()
			r.fatalErr = fmt.Errorf("copy apply entry: %w", err)
			r.stopped = true
			r.cancel()
			r.applyCond.Broadcast()
			r.mu.Unlock()
			return
		}
		msg := core.ApplyMsg{CommandValid: true, Command: owned.Command, CommandIndex: index, CommandTerm: owned.Term, Internal: owned.Internal}
		select {
		case r.applyCh <- msg:
		case <-r.ctx.Done():
			return
		}
	}
}

func (r *Raft) InstallSnapshot(ctx context.Context, args core.InstallSnapshotArgs) (core.InstallSnapshotReply, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	reply := core.InstallSnapshotReply{Term: r.term}
	if err := r.checkLocked(ctx); err != nil {
		return reply, err
	}
	return reply, ErrUnsupported
}
