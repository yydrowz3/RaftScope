import { beforeEach, afterEach, expect, test, vi } from "vitest";
import { StrictMode, act } from "react";
import { render } from "vitest-browser-react";
import { AppProviders } from "@/app/providers";
import { ConnectionStatus, ClusterSummary } from "./status";
import { useCluster } from "@/stores/cluster";
import { clusterEvent, clusterState } from "@/test/fixtures";
import { mockAPI, renderConsole } from "@/test/helpers";
import { MockEventSource, stream } from "@/test/stream";
import { acquireEvents } from "@/api/events";
import i18n, { setLanguage } from "@/i18n";

beforeEach(() => {
  mockAPI();
});
afterEach(() => {
  vi.unstubAllGlobals();
});
test("first state, stale view, reconnect and reset are shared", async () => {
  const { screen } = await renderConsole();
  await expect.poll(() => MockEventSource.instances.length).toBeGreaterThan(0);
  await act(() => {
    stream().open();
    stream().send("state", clusterState());
  });
  await expect.element(screen.getByText("Live connection", { exact: true })).toBeVisible();
  await expect.element(screen.getByText("test-cluster", { exact: true })).toBeVisible();
  await act(() => {
    stream().send("event", clusterEvent(1));
    stream().send("event", clusterEvent(1));
    stream().fail();
  });
  expect(useCluster.getState().events).toHaveLength(1);
  await expect.element(screen.getByText("Disconnected · stale data")).toBeVisible();
  await expect.element(screen.getByText("test-cluster", { exact: true })).toBeVisible();
  await act(() => {
    stream().open();
    stream().send("state", clusterState());
  });
  await expect.element(screen.getByText("Live connection", { exact: true })).toBeVisible();
  useCluster.getState().selectLog({ nodeId: 0, index: 2 });
  await act(() => stream().send("reset", clusterState("new-cluster")));
  expect(useCluster.getState().events).toHaveLength(0);
  expect(useCluster.getState().selectedLog).toBeNull();
  await expect.element(screen.getByText("new-cluster", { exact: true })).toBeVisible();
});
test("500-event limit, generation changes and obsolete frames", async () => {
  const screen = await render(
    <AppProviders>
      <ClusterSummary />
      <ConnectionStatus />
    </AppProviders>,
  );
  await expect.poll(() => MockEventSource.instances.length).toBe(1);
  await act(() => {
    stream().send("state", clusterState());
    for (let i = 1; i <= 550; i++) stream().send("event", clusterEvent(i));
  });
  expect(useCluster.getState().events).toHaveLength(500);
  expect(useCluster.getState().events[0].sequence).toBe(51);
  await act(() => {
    stream().send("state", clusterState("new"));
    stream().send("event", clusterEvent(551));
  });
  expect(useCluster.getState().events).toHaveLength(0);
  await expect.element(screen.getByText("new", { exact: true })).toBeVisible();
});
test("StrictMode cleanup, reference counting and live updates preserve login drafts", async () => {
  const screen = await render(
    <StrictMode>
      <AppProviders>
        <ConnectionStatus />
        <ClusterSummary />
      </AppProviders>
    </StrictMode>,
  );
  await expect.poll(() => MockEventSource.instances.filter((s) => !s.closed)).toHaveLength(1);
  const source = stream();
  const release = acquireEvents();
  release();
  release();
  expect(source.closed).toBe(false);
  await screen.unmount();
  expect(source.closed).toBe(true);
  const app = await renderConsole();
  await app.screen.getByRole("button", { name: "Administrator sign in" }).click();
  await app.screen.getByLabelText("Administrator password").fill("draft-secret");
  await act(() => {
    const state = clusterState();
    stream().send("state", state);
    stream().send("state", { ...state, network: { ...state.network, sent: 99 } });
  });
  await expect
    .element(app.screen.getByLabelText("Administrator password"))
    .toHaveValue("draft-secret");
  await app.screen.getByRole("button", { name: "Close sign in" }).click();
});

test("five-node states and events validate membership and the complete matrix", async () => {
  await renderConsole();
  await expect.poll(() => MockEventSource.instances.length).toBeGreaterThan(0);
  const valid = clusterState();
  await act(() => stream().send("state", valid));
  expect(useCluster.getState().state?.nodes.map((node) => node.id)).toEqual([0, 1, 2, 3, 4]);
  for (const id of [3, 4]) {
    await act(() => stream().send("event", clusterEvent(id, "test-cluster", id)));
  }
  expect(useCluster.getState().events.map((event) => event.nodeId)).toEqual([3, 4]);
  for (const id of [-1, 1.5, 5]) {
    await act(() => stream().send("event", clusterEvent(10, "test-cluster", id)));
    expect(useCluster.getState().events).toHaveLength(2);
    expect(useCluster.getState().connection).toBe("reconnecting");
  }
  const malformed: ((state: ReturnType<typeof clusterState>) => void)[] = [
    (state) => {
      state.nodes = [];
      state.network.links = [];
    },
    (state) => {
      state.nodes[4].id = 3;
    },
    (state) => {
      state.nodes[4].id = 5;
    },
    (state) => {
      state.network.links.pop();
    },
    (state) => {
      state.network.links[4].pop();
    },
    (state) => {
      state.network.links[4].push(true);
    },
    (state) => {
      state.network.links[4][3] = false;
    },
    (state) => {
      state.network.links[4][4] = false;
    },
    (state) => {
      (state.network.links[4] as unknown[])[3] = null;
    },
    (state) => {
      (state.network.links[4] as unknown[])[3] = 1;
    },
    (state) => {
      (state.network.links as unknown[])[4] = null;
    },
  ];
  for (const change of malformed) {
    await act(() => stream().send("state", valid));
    const previous = useCluster.getState().state;
    const invalid = clusterState();
    change(invalid);
    await act(() => stream().send("state", invalid));
    expect(useCluster.getState().state).toBe(previous);
    expect(useCluster.getState().connection).toBe("reconnecting");
  }
  await act(() => stream().send("reset", clusterState("new-five-node-cluster")));
  expect(useCluster.getState().connection).toBe("live");
  expect(useCluster.getState().state?.nodes).toHaveLength(5);
  expect(useCluster.getState().events).toHaveLength(0);
});

test("localized descriptors preserve legacy payloads and reject malformed params", async () => {
  await renderConsole();
  await expect.poll(() => MockEventSource.instances.length).toBeGreaterThan(0);
  await act(() => stream().send("state", clusterState()));
  for (const message of [
    null,
    { key: 123 },
    { key: "future.key", params: { nested: {} } },
    { key: "future.key", params: [] },
  ]) {
    await act(() => stream().send("event", { ...clusterEvent(1), message }));
    expect(useCluster.getState().events).toHaveLength(0);
    expect(useCluster.getState().connection).toBe("reconnecting");
    const previous = useCluster.getState().state;
    await act(() =>
      stream().send("state", {
        ...clusterState(),
        scenario: { ...clusterState().scenario, stepMessage: message },
      }),
    );
    expect(useCluster.getState().state).toBe(previous);
  }
  await act(() =>
    stream().send("event", {
      ...clusterEvent(1),
      message: { key: "future.key", params: { count: 2, value: "raw" } },
    }),
  );
  expect(useCluster.getState().events).toHaveLength(1);
});

test("QPS cards show server values, stale data, reconnection and reset", async () => {
  const { screen } = await renderConsole();
  await expect.poll(() => MockEventSource.instances.length).toBeGreaterThan(0);
  const state = clusterState();
  state.metrics = { windowSeconds: 5, completedQps: 3.4, successQps: 2.2 };
  await act(() => stream().send("state", state));
  const completed = screen.getByLabelText("Completed QPS", { exact: true });
  const successful = screen.getByLabelText("Successful QPS", { exact: true });
  await expect.element(completed.getByText("3.4", { exact: true })).toBeVisible();
  await expect.element(successful.getByText("2.2", { exact: true })).toBeVisible();
  await expect.element(completed.getByText("Last 5 seconds")).toBeVisible();
  await act(() => stream().fail());
  await expect.element(completed.getByText("3.4", { exact: true })).toBeVisible();
  await expect.element(completed.getByText("Stale data", { exact: true })).toBeVisible();
  await expect.element(successful.getByText("Stale data", { exact: true })).toBeVisible();
  state.metrics = { windowSeconds: 5, completedQps: 1, successQps: 0.6 };
  await act(() => {
    stream().open();
    stream().send("state", state);
  });
  await expect.element(completed.getByText("1.0", { exact: true })).toBeVisible();
  await expect.element(successful.getByText("0.6", { exact: true })).toBeVisible();
  await expect.element(completed.getByText("Stale data", { exact: true })).not.toBeInTheDocument();
  await act(() => stream().send("reset", clusterState("reset-qps")));
  await expect.element(completed.getByText("0.0", { exact: true })).toBeVisible();
  await expect.element(successful.getByText("0.0", { exact: true })).toBeVisible();
  for (const [language, label, window] of [
    ["zh-CN", "完成 QPS", "近 5 秒"],
    ["ja", "完了 QPS", "直近 5 秒"],
  ] as const) {
    await act(() => setLanguage(language));
    const card = screen.getByLabelText(label, { exact: true });
    await expect.element(card.getByText(window, { exact: true })).toBeVisible();
    await expect
      .element(
        card.getByText((0).toLocaleString(language, { minimumFractionDigits: 1 }), { exact: true }),
      )
      .toBeVisible();
  }
  await act(() => i18n.changeLanguage("en"));
});

test("SSE rejects missing, malformed and inconsistent QPS metrics", async () => {
  await renderConsole();
  await expect.poll(() => MockEventSource.instances.length).toBeGreaterThan(0);
  const metrics: unknown[] = [
    undefined,
    null,
    {},
    { windowSeconds: 1, completedQps: 0, successQps: 0 },
    { windowSeconds: 5, completedQps: -1, successQps: 0 },
    { windowSeconds: 5, completedQps: 1, successQps: -1 },
    { windowSeconds: 5, completedQps: 1, successQps: 2 },
    { windowSeconds: 5, completedQps: "1", successQps: 0 },
    { windowSeconds: 5, completedQps: 1, successQps: "0" },
    { windowSeconds: 5, completedQps: Infinity, successQps: 0 },
    { windowSeconds: 5, completedQps: 1, successQps: NaN },
  ];
  for (const invalid of metrics) {
    await act(() => stream().send("state", clusterState()));
    const previous = useCluster.getState().state;
    await act(() => stream().send("state", { ...clusterState(), metrics: invalid }));
    expect(useCluster.getState().state).toBe(previous);
    expect(useCluster.getState().connection).toBe("reconnecting");
  }
  // JSON can represent an overflowing number even though it has no Infinity literal.
  await act(() => stream().send("state", clusterState()));
  const previous = useCluster.getState().state;
  await act(() => {
    const data = JSON.stringify(clusterState()).replace('"completedQps":0', '"completedQps":1e400');
    stream().dispatchEvent(new MessageEvent("state", { data }));
  });
  expect(useCluster.getState().state).toBe(previous);
  expect(useCluster.getState().connection).toBe("reconnecting");
});
