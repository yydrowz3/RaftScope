// Package api defines the HTTP/SSE wire contract documented in docs/api.md.
// Types do not imply that the associated business routes are implemented yet.
package api

import (
	"time"

	"kvserver-demo/internal/core"
)

type NodeID int

type Role string

const (
	RoleFollower  Role = "follower"
	RoleCandidate Role = "candidate"
	RoleLeader    Role = "leader"
)

type ErrorCode string

const (
	Unauthorized     ErrorCode = "UNAUTHORIZED"
	AdminUnavailable ErrorCode = "ADMIN_UNAVAILABLE"
	NoKey            ErrorCode = "NO_KEY"
	VersionConflict  ErrorCode = "VERSION_CONFLICT"
	WrongLeader      ErrorCode = "WRONG_LEADER"
	Timeout          ErrorCode = "TIMEOUT"
	WriteUnknown     ErrorCode = "WRITE_UNKNOWN"
	CapacityExceeded ErrorCode = "CAPACITY_EXCEEDED"
	RateLimited      ErrorCode = "RATE_LIMITED"
	ScenarioBusy     ErrorCode = "SCENARIO_BUSY"
	InvalidArgument  ErrorCode = "INVALID_ARGUMENT"
)

// LocalizedMessage describes presentation without choosing a viewer language.
// Params contain JSON strings or numbers, never translated prose.
type LocalizedMessage struct {
	Key    string         `json:"key"`
	Params map[string]any `json:"params,omitempty"`
}

func CloneMessage(message *LocalizedMessage) *LocalizedMessage {
	if message == nil {
		return nil
	}
	result := *message
	if message.Params != nil {
		result.Params = make(map[string]any, len(message.Params))
		for key, value := range message.Params {
			result.Params[key] = value
		}
	}
	return &result
}

type Error struct {
	Code    ErrorCode `json:"code"`
	Message string    `json:"message"`
}

type HealthResponse struct {
	Status string `json:"status"` // Always "ok".
}

type LoginRequest struct {
	Password string `json:"password"`
}

type SessionResponse struct {
	Authenticated   bool       `json:"authenticated"`
	AdminConfigured bool       `json:"adminConfigured"`
	ExpiresAt       *time.Time `json:"expiresAt"`
}

type KVValue struct {
	Value   string `json:"value"`
	Version uint64 `json:"version,string"`
}

type PutRequest struct {
	Key     string `json:"key"`
	Value   string `json:"value"`
	Version uint64 `json:"version,string"`
}

type KVResponse struct {
	ClusterID  string `json:"clusterId"`
	RequestID  string `json:"requestId"`
	Key        string `json:"key"`
	Value      string `json:"value"`
	Version    uint64 `json:"version,string"`
	DurationMs int64  `json:"durationMs"`
}

type LogSummary struct {
	Index    int    `json:"index"`
	Term     int    `json:"term"`
	Internal bool   `json:"internal"`
	Summary  string `json:"summary"`
}

type NodeState struct {
	ID            NodeID             `json:"id"`
	InstanceID    string             `json:"instanceId"`
	Running       bool               `json:"running"`
	Role          Role               `json:"role"`
	Term          int                `json:"term"`
	FirstLogIndex int                `json:"firstLogIndex"`
	LastLogIndex  int                `json:"lastLogIndex"`
	CommitIndex   int                `json:"commitIndex"`
	LastApplied   int                `json:"lastApplied"`
	SnapshotIndex int                `json:"snapshotIndex"`
	SnapshotTerm  int                `json:"snapshotTerm"`
	StateBytes    int                `json:"stateBytes"`
	SnapshotBytes int                `json:"snapshotBytes"`
	Logs          []LogSummary       `json:"logs"`
	KV            map[string]KVValue `json:"kv"`
}

// The matrix is symmetric with true diagonal; IDs index its rows and columns.
type NetworkMatrix [core.NodeCount][core.NodeCount]bool

type NetworkRequest struct {
	Links NetworkMatrix `json:"links"`
}

type NetworkState struct {
	Links     NetworkMatrix `json:"links"`
	Sent      uint64        `json:"sent"`
	Succeeded uint64        `json:"succeeded"`
	Failed    uint64        `json:"failed"`
}

type Operation string

const (
	OperationGet Operation = "get"
	OperationPut Operation = "put"
)

type RecentOperation struct {
	ClusterID  string    `json:"clusterId"`
	RequestID  string    `json:"requestId"`
	Time       time.Time `json:"time"`
	Operation  Operation `json:"operation"`
	Key        string    `json:"key"`
	DurationMs int64     `json:"durationMs"`
	Result     *KVValue  `json:"result"` // Exactly one of Result/Error is non-nil.
	Error      *Error    `json:"error"`
}

type ScenarioID string

const (
	ElectionReplication ScenarioID = "election-replication"
	LeaderFailover      ScenarioID = "leader-failover"
	NetworkPartition    ScenarioID = "network-partition"
	SnapshotCatchup     ScenarioID = "snapshot-catchup"
)

type ScenarioStatus string

const (
	ScenarioIdle       ScenarioStatus = "idle"
	ScenarioRunning    ScenarioStatus = "running"
	ScenarioCancelling ScenarioStatus = "cancelling"
	ScenarioCompleted  ScenarioStatus = "completed"
	ScenarioFailed     ScenarioStatus = "failed"
	ScenarioCancelled  ScenarioStatus = "cancelled"
)

type ScenarioRequest struct {
	ID ScenarioID `json:"id"`
}

type ScenarioState struct {
	StepMessage   *LocalizedMessage `json:"stepMessage,omitempty"`
	ReasonMessage *LocalizedMessage `json:"reasonMessage,omitempty"`
	RunID         *string           `json:"runId"`
	ID            *ScenarioID       `json:"id"`
	Name          string            `json:"name"`
	Status        ScenarioStatus    `json:"status"`
	Step          string            `json:"step"`
	StepIndex     int               `json:"stepIndex"`
	TotalSteps    int               `json:"totalSteps"`
	Progress      float64           `json:"progress"`
	Reason        *string           `json:"reason"`
}

// KVMetrics reports logical KV completions in the last WindowSeconds seconds.
type KVMetrics struct {
	WindowSeconds float64 `json:"windowSeconds"`
	CompletedQPS  float64 `json:"completedQps"`
	SuccessQPS    float64 `json:"successQps"`
}

type ClusterState struct {
	ClusterID        string            `json:"clusterId"`
	Metrics          KVMetrics         `json:"metrics"`
	Nodes            []NodeState       `json:"nodes"`
	Network          NetworkState      `json:"network"`
	RecentOperations []RecentOperation `json:"recentOperations"`
	Scenario         ScenarioState     `json:"scenario"`
}

type EventType string

const (
	EventRoleChanged       EventType = "role-changed"
	EventLogAppended       EventType = "log-appended"
	EventCommitted         EventType = "committed"
	EventApplied           EventType = "applied"
	EventSnapshotCreated   EventType = "snapshot-created"
	EventSnapshotInstalled EventType = "snapshot-installed"
	EventNodeStarted       EventType = "node-started"
	EventNodeStopped       EventType = "node-stopped"
	EventNetworkChanged    EventType = "network-changed"
	EventClusterReset      EventType = "cluster-reset"
	EventOperationFinished EventType = "operation-finished"
	EventScenarioStep      EventType = "scenario-step"
	EventScenarioFinished  EventType = "scenario-finished"
)

type Event struct {
	Message   *LocalizedMessage `json:"message,omitempty"`
	ClusterID string            `json:"clusterId"`
	Sequence  uint64            `json:"sequence"`
	Time      time.Time         `json:"time"`
	NodeID    *NodeID           `json:"nodeId"` // nil for cluster-wide events; node 0 is valid.
	Type      EventType         `json:"type"`
	Summary   string            `json:"summary"`
}

type SSEName string

const (
	SSEState SSEName = "state"
	SSEEvent SSEName = "event"
	SSEReset SSEName = "reset"
)

// SSEReset carries the full replacement ClusterState, just like SSEState.
