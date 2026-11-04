import { vi } from "vitest";
import { useCluster } from "@/stores/cluster";
export class MockEventSource extends EventTarget {
  static instances: MockEventSource[] = [];
  closed = false;
  onerror: (() => void) | null = null;
  onopen: (() => void) | null = null;
  url: string;
  constructor(url: string) {
    super();
    this.url = url;
    MockEventSource.instances.push(this);
  }
  close() {
    this.closed = true;
  }
  send(name: string, payload: unknown) {
    if (!this.closed) this.dispatchEvent(new MessageEvent(name, { data: JSON.stringify(payload) }));
  }
  fail() {
    this.onerror?.();
  }
  open() {
    this.onopen?.();
  }
}
export function mockStream() {
  MockEventSource.instances = [];
  useCluster.setState({
    clusterId: null,
    state: null,
    events: [],
    generation: 0,
    resetNotice: false,
    connection: "closed",
    selectedLog: null,
  });
  vi.stubGlobal("EventSource", MockEventSource);
}
export function stream() {
  return MockEventSource.instances.at(-1)!;
}
