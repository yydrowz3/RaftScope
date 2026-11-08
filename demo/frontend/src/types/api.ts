// HTTP/SSE wire contract: demo/docs/api.md. Versions remain decimal strings.
// Validated against the current cluster membership at the SSE boundary.
export type NodeId = number;
export type Role = "follower" | "candidate" | "leader";
// Canonical decimal uint64 string; keep it as text even when it looks small.
export type Version = string;
export type Timestamp = string; // RFC 3339 UTC.

export type ErrorCode =
  | "UNAUTHORIZED"
  | "ADMIN_UNAVAILABLE"
  | "NO_KEY"
  | "VERSION_CONFLICT"
  | "WRONG_LEADER"
  | "TIMEOUT"
  | "WRITE_UNKNOWN"
  | "CAPACITY_EXCEEDED"
  | "RATE_LIMITED"
  | "SCENARIO_BUSY"
  | "INVALID_ARGUMENT";

export interface ApiError {
  code: ErrorCode;
  message: string;
}

export interface HealthResponse {
  status: "ok";
}

export interface LoginRequest {
  password: string;
}

export interface SessionResponse {
  authenticated: boolean;
  adminConfigured: boolean;
  expiresAt: Timestamp | null;
}

export interface KVValue {
  value: string;
  version: Version;
}

export interface PutRequest {
  key: string;
  value: string;
  version: Version;
}

export interface KVResponse extends KVValue {
  clusterId: string;
  requestId: string;
  key: string;
  durationMs: number;
}

export interface LogSummary {
  index: number;
  term: number;
  internal: boolean;
  summary: string;
}

export interface NodeState {
  id: NodeId;
  instanceId: string;
  running: boolean;
  role: Role;
  term: number;
  firstLogIndex: number;
  lastLogIndex: number;
  commitIndex: number;
  lastApplied: number;
  snapshotIndex: number;
  snapshotTerm: number;
  stateBytes: number;
  snapshotBytes: number;
  logs: LogSummary[];
  kv: Record<string, KVValue>;
}

export type NetworkMatrix = boolean[][];

export interface NetworkRequest {
  links: NetworkMatrix;
}

export interface NetworkState extends NetworkRequest {
  sent: number;
  succeeded: number;
  failed: number;
}

export type Operation = "get" | "put";

export interface RecentOperation {
  clusterId: string;
  requestId: string;
  time: Timestamp;
  operation: Operation;
  key: string;
  durationMs: number;
  result: KVValue | null;
  error: ApiError | null;
}

export type ScenarioId =
  | "election-replication"
  | "leader-failover"
  | "network-partition"
  | "snapshot-catchup";

export type ScenarioStatus =
  | "idle"
  | "running"
  | "cancelling"
  | "completed"
  | "failed"
  | "cancelled";

export interface ScenarioRequest {
  id: ScenarioId;
}

export interface LocalizedMessage {
  key: string;
  params?: Record<string, string | number>;
}

export interface ScenarioState {
  stepMessage?: LocalizedMessage;
  reasonMessage?: LocalizedMessage;
  runId: string | null;
  id: ScenarioId | null;
  name: string;
  status: ScenarioStatus;
  step: string;
  stepIndex: number;
  totalSteps: number;
  progress: number;
  reason: string | null;
}

export interface KVMetrics {
  windowSeconds: number;
  completedQps: number;
  successQps: number;
}

export interface ClusterState {
  clusterId: string;
  metrics: KVMetrics;
  nodes: NodeState[];
  network: NetworkState;
  recentOperations: RecentOperation[];
  scenario: ScenarioState;
}

export type EventType =
  | "role-changed"
  | "log-appended"
  | "committed"
  | "applied"
  | "snapshot-created"
  | "snapshot-installed"
  | "node-started"
  | "node-stopped"
  | "network-changed"
  | "cluster-reset"
  | "operation-finished"
  | "scenario-step"
  | "scenario-finished";

export interface ClusterEvent {
  message?: LocalizedMessage;
  clusterId: string;
  sequence: number;
  time: Timestamp;
  nodeId: NodeId | null;
  type: EventType;
  summary: string;
}

// The reset payload replaces all state and clears history from the old cluster.
export interface SSEPayloads {
  state: ClusterState;
  event: ClusterEvent;
  reset: ClusterState;
}
export type SSEName = keyof SSEPayloads;
