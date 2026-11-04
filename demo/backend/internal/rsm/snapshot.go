package rsm

import (
	"errors"
	"fmt"

	"kvserver-demo/internal/codec"
	"kvserver-demo/internal/core"
	"kvserver-demo/internal/raft"
)

const DefaultSnapshotBytes = 64 * 1024

type Recovery struct {
	Index, Term int
	Snapshot    []byte
}
type Snapshotter interface {
	Snapshot(int, []byte) error
	State() core.NodeState
}
type snapshotData struct {
	Format, LastApplied, LastTerm int
	State                         []byte
}

func decodeSnapshot(raw []byte, index, term int) (snapshotData, error) {
	var data snapshotData
	if err := codec.Decode(raw, &data); err != nil {
		return data, fmt.Errorf("decode RSM snapshot: %w", err)
	}
	if data.Format != 1 || index <= 0 || term <= 0 || data.LastApplied != index || data.LastTerm != term {
		return data, errors.New("RSM snapshot boundary mismatch")
	}
	return data, nil
}
func (r *RSM) restoreInitial(recovery Recovery) error {
	if recovery.Index == 0 && recovery.Term == 0 && len(recovery.Snapshot) == 0 {
		return nil
	}
	data, err := decodeSnapshot(recovery.Snapshot, recovery.Index, recovery.Term)
	if err != nil {
		return err
	}
	if err := r.machine.Restore(data.State); err != nil {
		return fmt.Errorf("restore initial state machine: %w", err)
	}
	r.lastApplied, r.lastTerm = data.LastApplied, data.LastTerm
	return nil
}
func (r *RSM) maybeSnapshotLocked() error {
	if r.snapshots == nil || r.snapshotBytes == 0 {
		return nil
	}
	state := r.snapshots.State()
	if r.lastApplied <= state.SnapshotIndex {
		return nil
	}
	if state.StateBytes < r.snapshotBytes && state.LastLogIndex-state.SnapshotIndex < raft.MaxRetainedEntries {
		return nil
	}
	raw, err := r.machine.Snapshot()
	if err != nil {
		return err
	}
	data, err := codec.Encode(snapshotData{Format: 1, LastApplied: r.lastApplied, LastTerm: r.lastTerm, State: raw})
	if err != nil {
		return err
	}
	if err := r.snapshots.Snapshot(r.lastApplied, data); err != nil {
		return err
	}
	if r.snapshots.State().SnapshotIndex == r.lastApplied {
		r.snapshotsCreated++
	}
	return nil
}
func (r *RSM) installLocked(msg core.ApplyMsg) error {
	if msg.SnapshotIndex <= r.lastApplied {
		return nil
	}
	data, err := decodeSnapshot(msg.Snapshot, msg.SnapshotIndex, msg.SnapshotTerm)
	if err != nil {
		return err
	}
	if err := r.machine.Restore(data.State); err != nil {
		return err
	}
	if err := r.rf.AckApplied(msg.SnapshotIndex); err != nil {
		return err
	}
	r.lastApplied, r.lastTerm = data.LastApplied, data.LastTerm
	r.snapshotsInstalled++
	for _, w := range r.waiters {
		if w.ready && w.index <= r.lastApplied {
			r.notifyLocked(w, completion{err: ErrSuperseded})
		}
	}
	return nil
}
