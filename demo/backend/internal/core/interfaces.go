// Package core defines dependency boundaries shared by the demo backend.
// It deliberately imports no course packages or HTTP DTOs.
package core

import "context"

// NodeCount fixes the membership of each demo cluster.
const NodeCount = 5

type NodeID int
type InstanceID string

type Role string

const (
	Follower  Role = "follower"
	Candidate Role = "candidate"
	Leader    Role = "leader"
)

// Storage owns one node's durable-in-memory state. Save replaces both slices
// atomically; Load returns the matching pair. Both directions must copy bytes.
// Node stop retains Storage; cluster reset allocates a new Storage per node.
type Storage interface {
	Save(raftState, snapshot []byte)
	Load() (raftState, snapshot []byte)
	Sizes() (raftStateBytes, snapshotBytes int)
}

// Peer binds its caller incarnation and captures the destination at call start.
// Neither requests nor responses may cross an instance restart. Honor ctx all
// the way through dispatch and response delivery. Cancellation must not leave
// an unbounded goroutine wrapping an uncancellable handler. A cancelled call
// may already have been delivered; implementations must preserve that fact.
type Peer interface {
	RequestVote(ctx context.Context, args RequestVoteArgs) (RequestVoteReply, error)
	AppendEntries(ctx context.Context, args AppendEntriesArgs) (AppendEntriesReply, error)
	InstallSnapshot(ctx context.Context, args InstallSnapshotArgs) (InstallSnapshotReply, error)
}

type LogEntry struct {
	Index    int
	Term     int
	Command  any
	Internal bool // Leader no-op: advances indices without invoking the KV machine.
}

type RequestVoteArgs struct {
	Term         int
	CandidateID  NodeID
	LastLogIndex int
	LastLogTerm  int
}

type RequestVoteReply struct {
	Term        int
	VoteGranted bool
}

type AppendEntriesArgs struct {
	Term         int
	LeaderID     NodeID
	PrevLogIndex int
	PrevLogTerm  int
	Entries      []LogEntry
	LeaderCommit int
}

type AppendEntriesReply struct {
	Term          int
	Success       bool
	ConflictTerm  int // -1 when the follower has no entry at PrevLogIndex.
	ConflictIndex int // First index for the conflicting term, or next available index.
}

type InstallSnapshotArgs struct {
	Term              int
	LeaderID          NodeID
	LastIncludedIndex int
	LastIncludedTerm  int
	Data              []byte
}

type InstallSnapshotReply struct {
	Term int
}

// Exactly one of CommandValid/SnapshotValid is true. Internal commands advance
// RSM lastApplied but never mutate KV or acknowledge a user's request.
// All indices are global indices; a snapshot boundary is not an array offset.
type ApplyMsg struct {
	CommandValid  bool
	Command       any
	CommandIndex  int
	CommandTerm   int
	Internal      bool
	SnapshotValid bool
	Snapshot      []byte
	SnapshotIndex int
	SnapshotTerm  int
}

type VersionedValue struct {
	Value   string
	Version uint64
}

// StateMachine is called in committed order by a single RSM application loop.
// Business outcomes (including conflicts) are returned as deterministic results;
// errors describe malformed commands or corrupt snapshots. Snapshot/Restore
// serialize machine state; the RSM separately records its applied index.
// View returns an independent map and synchronizes with application.
type StateMachine interface {
	Apply(command any) (result any, err error)
	Snapshot() ([]byte, error)
	Restore(snapshot []byte) error
	View() map[string]VersionedValue
}

type LogSummary struct {
	Index    int
	Term     int
	Internal bool
	Summary  string
}

// NodeState is a copied observation, never a consensus read. A stopped node's
// last role may be stale. Multiple nodes can locally report Leader.
type NodeState struct {
	ID            NodeID
	InstanceID    InstanceID
	Running       bool
	Role          Role
	Term          int
	FirstLogIndex int // SnapshotIndex+1; LastLogIndex may be smaller for an empty log.
	LastLogIndex  int
	CommitIndex   int
	LastApplied   int // State machine application, not delivery to an apply channel.
	SnapshotIndex int
	SnapshotTerm  int
	StateBytes    int
	SnapshotBytes int
	Logs          []LogSummary
	KV            map[string]VersionedValue
}

// ReadOnlyNode returns owned slices/maps and must not submit a Raft proposal.
// Copy under node locks, then release them before serialization or observer
// callbacks so consumers cannot block replication.
type ReadOnlyNode interface {
	State() NodeState
}
