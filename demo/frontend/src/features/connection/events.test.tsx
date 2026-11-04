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
  await expect.element(screen.getByText("实时连接", { exact: true })).toBeVisible();
  await expect.element(screen.getByText("test-cluster", { exact: true })).toBeVisible();
  await act(() => {
    stream().send("event", clusterEvent(1));
    stream().send("event", clusterEvent(1));
    stream().fail();
  });
  expect(useCluster.getState().events).toHaveLength(1);
  await expect.element(screen.getByText("连接中断 · 数据已过期")).toBeVisible();
  await expect.element(screen.getByText("test-cluster", { exact: true })).toBeVisible();
  await act(() => {
    stream().open();
    stream().send("state", clusterState());
  });
  await expect.element(screen.getByText("实时连接", { exact: true })).toBeVisible();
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
  expect(MockEventSource.instances.filter((s) => !s.closed)).toHaveLength(1);
  const source = stream();
  const release = acquireEvents();
  release();
  release();
  expect(source.closed).toBe(false);
  await screen.unmount();
  expect(source.closed).toBe(true);
  const app = await renderConsole();
  await app.screen.getByRole("button", { name: "管理员登录" }).click();
  await app.screen.getByLabelText("管理员密码").fill("draft-secret");
  await act(() => {
    const state = clusterState();
    stream().send("state", state);
    stream().send("state", { ...state, network: { ...state.network, sent: 99 } });
  });
  await expect.element(app.screen.getByLabelText("管理员密码")).toHaveValue("draft-secret");
  await app.screen.getByRole("button", { name: "关闭登录" }).click();
});
