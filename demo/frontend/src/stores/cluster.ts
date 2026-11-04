import { create } from "zustand";
import type { ClusterEvent, ClusterState, NodeId } from "@/types/api";
export type Connection = "connecting" | "live" | "reconnecting" | "closed";
type Selection = { nodeId: NodeId; index: number } | null;
interface ClusterStore {
  clusterId: string | null;
  state: ClusterState | null;
  events: ClusterEvent[];
  connection: Connection;
  generation: number;
  resetNotice: boolean;
  selectedLog: Selection;
  receiveState: (state: ClusterState, reset?: boolean) => void;
  receiveEvent: (event: ClusterEvent) => void;
  setConnection: (connection: Connection) => void;
  selectLog: (selection: Selection) => void;
  dismissReset: () => void;
}
export const useCluster = create<ClusterStore>((set) => ({
  clusterId: null,
  state: null,
  events: [],
  connection: "closed",
  generation: 0,
  resetNotice: false,
  selectedLog: null,
  receiveState: (state, reset = false) =>
    set((old) => {
      const changed = old.clusterId !== state.clusterId || reset;
      return {
        state,
        clusterId: state.clusterId,
        connection: "live",
        ...(changed
          ? {
              events: [],
              selectedLog: null,
              generation: old.generation + 1,
              resetNotice: old.clusterId !== null,
            }
          : {}),
      };
    }),
  receiveEvent: (event) =>
    set((old) => {
      if (old.clusterId !== event.clusterId || event.sequence <= (old.events.at(-1)?.sequence ?? 0))
        return old;
      return { events: [...old.events, event].slice(-500) };
    }),
  setConnection: (connection) => set({ connection }),
  selectLog: (selectedLog) => set({ selectedLog }),
  dismissReset: () => set({ resetNotice: false }),
}));
