package raft

import (
	"bytes"
	"fmt"

	"kvserver-demo/internal/codec"
	"kvserver-demo/internal/core"
)

type persistentState struct {
	Version  int
	Term     int
	VotedFor int
	Log      []core.LogEntry
}

func (r *Raft) persistLocked() error {
	data, err := codec.Encode(persistentState{Version: 1, Term: r.term, VotedFor: r.votedFor, Log: r.log})
	if err != nil {
		r.fatalErr = fmt.Errorf("persist raft: %w", err)
		r.stopped = true
		r.cancel()
		r.applyCond.Broadcast()
		return r.fatalErr
	}
	r.store.Save(data, r.snapshot)
	return nil
}

func (r *Raft) restore(data, snapshot []byte) error {
	if len(data) == 0 {
		if len(snapshot) != 0 {
			return fmt.Errorf("snapshot has no paired raft state")
		}
		return nil
	}
	var state persistentState
	if err := codec.Decode(data, &state); err != nil {
		return fmt.Errorf("restore raft: %w", err)
	}
	if state.Version != 1 || state.Term < 0 || state.VotedFor < -1 || state.VotedFor >= core.NodeCount || len(state.Log) == 0 {
		return fmt.Errorf("invalid persisted raft metadata")
	}
	boundary := state.Log[0]
	if boundary.Index < 0 || boundary.Term < 0 || boundary.Term > state.Term || boundary.Command != nil || boundary.Internal ||
		(boundary.Index == 0 && boundary.Term != 0) || (boundary.Index > 0 && boundary.Term == 0) {
		return fmt.Errorf("invalid persisted snapshot boundary")
	}
	for i, entry := range state.Log {
		if entry.Index != boundary.Index+i || entry.Term < 0 || entry.Term > state.Term ||
			(i > 0 && (entry.Term == 0 || entry.Term < state.Log[i-1].Term)) {
			return fmt.Errorf("invalid persisted log at offset %d", i)
		}
	}
	r.term, r.votedFor, r.log = state.Term, state.VotedFor, state.Log
	r.snapshot = bytes.Clone(snapshot)
	return nil
}
