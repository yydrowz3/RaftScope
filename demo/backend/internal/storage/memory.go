// Package storage implements per-node durable state for simulated restarts.
// Storage lives only in this process: a cluster reset creates new stores.
package storage

import (
	"bytes"
	"sync"

	"kvserver-demo/internal/core"
)

// Memory atomically owns a Raft state/snapshot pair. Its zero value is ready
// for use. Keep this object across node restarts; do not copy it after use.
type Memory struct {
	mu        sync.RWMutex
	raftState []byte
	snapshot  []byte
}

var _ core.Storage = (*Memory)(nil)

func New() *Memory { return &Memory{} }

// Save copies both inputs before returning; callers may then reuse them.
func (m *Memory) Save(raftState, snapshot []byte) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.raftState = bytes.Clone(raftState)
	m.snapshot = bytes.Clone(snapshot)
}

func (m *Memory) Load() (raftState, snapshot []byte) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return bytes.Clone(m.raftState), bytes.Clone(m.snapshot)
}

func (m *Memory) Sizes() (raftStateBytes, snapshotBytes int) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return len(m.raftState), len(m.snapshot)
}
