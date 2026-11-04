package raft

import (
	"fmt"

	"kvserver-demo/internal/codec"
	"kvserver-demo/internal/core"
)

// AckApplied is called only after the ordered state machine finishes a message.
// Delivery to ApplyCh is intentionally not reported as application success.
// Snapshot messages may jump indices. An already-delivered snapshot may be
// acknowledged even after a newer snapshot has replaced the stored boundary.
func (r *Raft) AckApplied(index int) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.stopped {
		return ErrStopped
	}
	if index <= r.lastApplied {
		return nil
	}
	if index > r.delivered || index > r.commitIndex {
		return ErrInvalidApply
	}
	r.lastApplied = index
	r.emitLocked(Applied, index)
	return nil
}

func (r *Raft) applier() {
	defer r.workerDone()
	for {
		r.mu.Lock()
		for !r.stopped && r.pendingSnapshot == nil && r.delivered >= r.commitIndex {
			r.applyCond.Wait()
		}
		if r.stopped {
			r.mu.Unlock()
			return
		}
		if r.pendingSnapshot != nil {
			msg := *r.pendingSnapshot
			r.pendingSnapshot = nil
			r.mu.Unlock()
			select {
			case r.applyCh <- msg:
			case <-r.ctx.Done():
				return
			}
			continue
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
