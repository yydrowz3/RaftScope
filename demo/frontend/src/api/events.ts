import { useCluster } from "@/stores/cluster";
import type { ClusterEvent, ClusterState } from "@/types/api";
import { apiURL } from "./url";

let source: EventSource | null = null;
let users = 0;

function validMessage(value: unknown): boolean {
  if (value === undefined) return true;
  if (!value || typeof value !== "object" || Array.isArray(value)) return false;
  const message = value as { key?: unknown; params?: unknown };
  return (
    typeof message.key === "string" &&
    (message.params === undefined ||
      (!!message.params &&
        typeof message.params === "object" &&
        !Array.isArray(message.params) &&
        Object.values(message.params).every(
          (item) => typeof item === "string" || (typeof item === "number" && Number.isFinite(item)),
        )))
  );
}
function statePayload(value: unknown): value is ClusterState {
  if (!value || typeof value !== "object") return false;
  const state = value as ClusterState;
  return (
    typeof state.clusterId === "string" &&
    state.metrics?.windowSeconds === 5 &&
    [state.metrics.completedQps, state.metrics.successQps].every(
      (rate) => typeof rate === "number" && Number.isFinite(rate) && rate >= 0,
    ) &&
    state.metrics.successQps <= state.metrics.completedQps &&
    Array.isArray(state.nodes) &&
    state.nodes.length > 0 &&
    state.nodes.every(
      (node, i) =>
        node?.id === i &&
        Array.isArray(node.logs) &&
        node.kv &&
        [
          node.term,
          node.commitIndex,
          node.lastApplied,
          node.snapshotIndex,
          node.lastLogIndex,
        ].every(Number.isSafeInteger),
    ) &&
    Array.isArray(state.network?.links) &&
    state.network.links.length === state.nodes.length &&
    state.network.links.every(
      (row) =>
        Array.isArray(row) &&
        row.length === state.nodes.length &&
        row.every((cell) => typeof cell === "boolean"),
    ) &&
    state.network.links.every(
      (row, i) => row[i] === true && row.every((cell, j) => cell === state.network.links[j][i]),
    ) &&
    Array.isArray(state.recentOperations) &&
    typeof state.scenario?.status === "string" &&
    validMessage(state.scenario.stepMessage) &&
    validMessage(state.scenario.reasonMessage)
  );
}
function eventPayload(value: unknown): value is ClusterEvent {
  if (!value || typeof value !== "object") return false;
  const event = value as ClusterEvent;
  const state = useCluster.getState().state;
  return (
    typeof event.clusterId === "string" &&
    Number.isSafeInteger(event.sequence) &&
    event.sequence > 0 &&
    (event.nodeId === null ||
      (Number.isSafeInteger(event.nodeId) &&
        event.nodeId >= 0 &&
        (!state ||
          state.clusterId !== event.clusterId ||
          state.nodes.some((node) => node.id === event.nodeId)))) &&
    typeof event.type === "string" &&
    typeof event.summary === "string" &&
    validMessage(event.message) &&
    typeof event.time === "string"
  );
}

// Reference counting allows multiple owners, while StrictMode's setup/cleanup
// cycle never leaves more than one live EventSource. Native EventSource retries.
export function acquireEvents(): () => void {
  users++;
  if (!source) {
    const current = new EventSource(apiURL("/events"), { withCredentials: true });
    source = current;
    useCluster.getState().setConnection("connecting");
    const receive = (kind: "state" | "event" | "reset") => (message: Event) => {
      if (source !== current) return;
      try {
        const payload: unknown = JSON.parse((message as MessageEvent).data);
        if (kind === "event" && eventPayload(payload)) useCluster.getState().receiveEvent(payload);
        else if (kind !== "event" && statePayload(payload))
          useCluster.getState().receiveState(payload, kind === "reset");
        else useCluster.getState().setConnection("reconnecting");
      } catch {
        useCluster.getState().setConnection("reconnecting");
      }
    };
    current.addEventListener("state", receive("state"));
    current.addEventListener("event", receive("event"));
    current.addEventListener("reset", receive("reset"));
    current.onerror = () => {
      if (source === current) useCluster.getState().setConnection("reconnecting");
    };
    current.onopen = () => {
      if (source === current)
        useCluster
          .getState()
          .setConnection(useCluster.getState().state ? "reconnecting" : "connecting");
    };
  }
  let released = false;
  return () => {
    if (released) return;
    released = true;
    if (--users === 0) {
      source?.close();
      source = null;
      useCluster.getState().setConnection("closed");
    }
  };
}
