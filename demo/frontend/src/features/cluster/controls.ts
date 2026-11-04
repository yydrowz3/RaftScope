import { ApiFailure, request } from "@/api/http";
import { useCluster } from "@/stores/cluster";
import type { ClusterState, NetworkMatrix, NodeId } from "@/types/api";
export type Control =
  | { kind: "start" | "stop"; id: NodeId }
  | { kind: "network"; links: NetworkMatrix }
  | { kind: "reset" };

function confirmed(action: Control, state: ClusterState, expected: ClusterState): boolean {
  if (state.clusterId !== expected.clusterId) return false;
  if (action.kind === "reset") return true;
  if (action.kind === "network")
    return state.network.links.every((row, i) =>
      row.every((link, j) => link === action.links[i][j]),
    );
  return state.nodes[action.id].running === (action.kind === "start");
}
function waitForState(
  action: Control,
  expected: ClusterState,
  initialId: string | null,
  signal: AbortSignal,
): Promise<void> {
  return new Promise((resolve, reject) => {
    let unsubscribe = () => {};
    const finish = (error?: unknown) => {
      unsubscribe();
      signal.removeEventListener("abort", abort);
      if (error) reject(error);
      else resolve();
    };
    const abort = () =>
      finish(
        new ApiFailure({
          code: "TIMEOUT",
          message:
            "The control request was sent, but live state is unconfirmed. Check the cluster state.",
        }),
      );
    const check = () => {
      const state = useCluster.getState().state;
      if (state && confirmed(action, state, expected)) {
        finish();
        return true;
      }
      if (
        state &&
        state.clusterId !== expected.clusterId &&
        (action.kind !== "reset" || state.clusterId !== initialId)
      ) {
        finish(
          new ApiFailure({
            code: "TIMEOUT",
            message: "The cluster changed. Check the new cluster state.",
          }),
        );
        return true;
      }
      return false;
    };
    if (signal.aborted) {
      abort();
      return;
    }
    if (check()) return;
    unsubscribe = useCluster.subscribe(check);
    signal.addEventListener("abort", abort, { once: true });
  });
}
export async function controlCluster(action: Control, signal: AbortSignal): Promise<void> {
  const initialId = useCluster.getState().clusterId;
  const path =
    action.kind === "network"
      ? "/network"
      : action.kind === "reset"
        ? "/cluster/reset"
        : `/nodes/${action.id}/${action.kind}`;
  const expected = await request<ClusterState>(path, {
    method: action.kind === "network" ? "PUT" : "POST",
    body: action.kind === "network" ? JSON.stringify({ links: action.links }) : undefined,
    signal,
  });
  // The response is used only to identify the target generation; Query stores no cluster snapshot.
  await waitForState(action, expected, initialId, signal);
}
