import type { EventType } from "@/types/api";
export const eventLabels: Record<EventType, string> = {
  "role-changed": "Role changed",
  "log-appended": "Log appended",
  committed: "Majority commit",
  applied: "State machine applied",
  "snapshot-created": "Snapshot created",
  "snapshot-installed": "Snapshot installed",
  "node-started": "Node started",
  "node-stopped": "Node stopped",
  "network-changed": "Network changed",
  "cluster-reset": "Cluster reset",
  "operation-finished": "Operation finished",
  "scenario-step": "Experiment step",
  "scenario-finished": "Experiment finished",
};
