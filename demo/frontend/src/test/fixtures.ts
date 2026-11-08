import type { ClusterEvent, ClusterState, NodeId } from "@/types/api";
export function clusterState(clusterId = "test-cluster"): ClusterState {
  return {
    clusterId,
    metrics: { windowSeconds: 5, completedQps: 0, successQps: 0 },
    nodes: Array.from({ length: 5 }, (_, id): NodeId => id).map((id) => ({
      id,
      instanceId: `instance-${id}`,
      running: true,
      role: id === 0 ? "leader" : "follower",
      term: 4,
      firstLogIndex: 1,
      lastLogIndex: 3,
      commitIndex: 2,
      lastApplied: 2,
      snapshotIndex: 0,
      snapshotTerm: 0,
      stateBytes: 1024,
      snapshotBytes: 0,
      logs: [
        { index: 1, term: 4, internal: true, summary: "leader no-op" },
        { index: 2, term: 4, internal: false, summary: "command" },
        { index: 3, term: 4, internal: false, summary: "command" },
      ],
      kv: { hello: { value: "你好", version: "1" } },
    })),
    network: {
      links: Array.from({ length: 5 }, () => Array<boolean>(5).fill(true)),
      sent: 32,
      succeeded: 30,
      failed: 2,
    },
    recentOperations: [],
    scenario: {
      runId: null,
      id: null,
      name: "",
      status: "idle",
      step: "",
      stepIndex: 0,
      totalSteps: 0,
      progress: 0,
      reason: null,
    },
  };
}
export function clusterEvent(
  sequence: number,
  clusterId = "test-cluster",
  nodeId: NodeId | null = 0,
): ClusterEvent {
  return {
    clusterId,
    sequence,
    nodeId,
    time: "2026-11-04T00:00:00Z",
    type: "committed",
    summary: `提交到索引 ${sequence}`,
  };
}
