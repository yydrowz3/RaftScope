// Package kv extracts the versioned state machine from src/kvraft1/server.go.
// Limits and deterministic business results are enforced during application,
// independently on every replica. Course packages are not imported.
package kv

import (
	"errors"
	"math"
	"sync"
	"unicode/utf8"

	"kvserver-demo/internal/codec"
	"kvserver-demo/internal/core"
)

const (
	MaxKeys       = 100
	MaxKeyBytes   = 256
	MaxValueBytes = 1024
)

type Code string

const (
	OK               Code = "OK"
	NoKey            Code = "NO_KEY"
	VersionConflict  Code = "VERSION_CONFLICT"
	CapacityExceeded Code = "CAPACITY_EXCEEDED"
	InvalidArgument  Code = "INVALID_ARGUMENT"
)

type Operation string

const (
	Get Operation = "get"
	Put Operation = "put"
)

type Command struct {
	Operation Operation
	Key       string
	Value     string
	Version   uint64
}
type Result struct {
	Code    Code
	Value   string
	Version uint64
}

func init() { codec.RegisterCommand(Command{}) }

type Machine struct {
	mu      sync.RWMutex
	entries map[string]core.VersionedValue
}

var _ core.StateMachine = (*Machine)(nil)

func New() *Machine { return &Machine{entries: make(map[string]core.VersionedValue)} }

func Validate(command Command) Code {
	if (command.Operation != Get && command.Operation != Put) || len(command.Key) == 0 || len(command.Key) > MaxKeyBytes || !utf8.ValidString(command.Key) {
		return InvalidArgument
	}
	if command.Operation == Put && (len(command.Value) > MaxValueBytes || !utf8.ValidString(command.Value)) {
		return InvalidArgument
	}
	return OK
}

func (m *Machine) Apply(value any) (any, error) {
	command, ok := value.(Command)
	if !ok {
		return nil, errors.New("kv: unknown command type")
	}
	if code := Validate(command); code != OK {
		return Result{Code: code}, nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	entry, exists := m.entries[command.Key]
	if command.Operation == Get {
		if !exists {
			return Result{Code: NoKey}, nil
		}
		return Result{Code: OK, Value: entry.Value, Version: entry.Version}, nil
	}
	if entry.Version != command.Version {
		return Result{Code: VersionConflict}, nil
	}
	if (!exists && len(m.entries) >= MaxKeys) || entry.Version == math.MaxUint64 {
		return Result{Code: CapacityExceeded}, nil
	}
	if m.entries == nil {
		m.entries = make(map[string]core.VersionedValue)
	}
	entry = core.VersionedValue{Value: command.Value, Version: entry.Version + 1}
	m.entries[command.Key] = entry
	return Result{Code: OK, Value: entry.Value, Version: entry.Version}, nil
}

// View is a debug copy. Consistent Get must still be submitted through Raft.
func (m *Machine) View() map[string]core.VersionedValue {
	m.mu.RLock()
	defer m.mu.RUnlock()
	copy := make(map[string]core.VersionedValue, len(m.entries))
	for key, value := range m.entries {
		copy[key] = value
	}
	return copy
}

type snapshotData struct {
	Format  int
	Entries map[string]core.VersionedValue
}

func (m *Machine) Snapshot() ([]byte, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return codec.Encode(snapshotData{Format: 1, Entries: m.entries})
}
func (m *Machine) Restore(raw []byte) error {
	var data snapshotData
	if err := codec.Decode(raw, &data); err != nil {
		return err
	}
	if data.Format != 1 || len(data.Entries) > MaxKeys {
		return errors.New("kv: invalid snapshot metadata")
	}
	for key, entry := range data.Entries {
		if entry.Version == 0 || Validate(Command{Operation: Put, Key: key, Value: entry.Value}) != OK {
			return errors.New("kv: invalid snapshot entry")
		}
	}
	if data.Entries == nil {
		data.Entries = make(map[string]core.VersionedValue)
	}
	m.mu.Lock()
	m.entries = data.Entries
	m.mu.Unlock()
	return nil
}
