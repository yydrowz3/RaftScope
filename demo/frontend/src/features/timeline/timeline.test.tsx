import { act } from "react";
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { mockAPI, renderConsole } from "@/test/helpers";
import { clusterEvent, clusterState } from "@/test/fixtures";
import { MockEventSource, stream } from "@/test/stream";
import { useCluster } from "@/stores/cluster";

beforeEach(() => mockAPI());
afterEach(() => vi.unstubAllGlobals());
async function loaded() {
  const result = await renderConsole();
  await expect.poll(() => MockEventSource.instances.length).toBeGreaterThan(0);
  await act(() => stream().send("state", clusterState()));
  return result.screen;
}
test("node zero, cluster events and type filters retain the shared cache", async () => {
  const screen = await loaded();
  await act(() => {
    stream().send("event", { ...clusterEvent(1), summary: "node-zero-commit" });
    stream().send("event", {
      ...clusterEvent(2, "test-cluster", 1),
      type: "role-changed",
      summary: "node-one-role",
    });
    stream().send("event", {
      ...clusterEvent(3, "test-cluster", null),
      type: "network-changed",
      summary: "cluster-network",
    });
  });
  await screen.getByLabelText("节点筛选").selectOptions("0");
  await expect.element(screen.getByText("node-zero-commit", { exact: true })).toBeVisible();
  await expect.element(screen.getByText("node-one-role", { exact: true })).not.toBeInTheDocument();
  await screen.getByLabelText("类型筛选").selectOptions("role-changed");
  await expect.element(screen.getByText("当前筛选下没有事件")).toBeVisible();
  expect(useCluster.getState().events).toHaveLength(3);
  await screen.getByLabelText("节点筛选").selectOptions("cluster");
  await screen.getByLabelText("类型筛选").selectOptions("all");
  await expect.element(screen.getByText("cluster-network", { exact: true })).toBeVisible();
  await act(() => stream().send("reset", clusterState("new")));
  await expect.element(screen.getByText("等待真实集群事件")).toBeVisible();
  await expect.element(screen.getByLabelText("节点筛选")).toHaveValue("all");
});
test("paused autoscroll keeps receiving and trimming events", async () => {
  const screen = await loaded();
  await act(() => {
    for (let i = 1; i <= 80; i++) stream().send("event", clusterEvent(i));
  });
  const viewport = document.querySelector<HTMLDivElement>(
    '[role="region"][aria-label="时间线滚动区域"]',
  )!;
  expect(viewport.scrollTop).toBeGreaterThan(0);
  await screen.getByRole("button", { name: "暂停自动滚动" }).click();
  await act(() => {
    viewport.scrollTop = 0;
    stream().send("event", clusterEvent(81));
  });
  expect(viewport.scrollTop).toBe(0);
  expect(useCluster.getState().events).toHaveLength(81);
  await act(() => {
    for (let i = 82; i <= 550; i++) stream().send("event", clusterEvent(i));
  });
  expect(useCluster.getState().events).toHaveLength(500);
  expect(useCluster.getState().events[0].sequence).toBe(51);
  await expect
    .element(screen.getByText("仅保留最近 500 条事件，更早事件已截断；暂停滚动不会保留过期事件。"))
    .toBeVisible();
  await screen.getByRole("button", { name: "恢复自动滚动" }).click();
  expect(viewport.scrollTop).toBeGreaterThan(0);
});

test("node four events can be selected from live membership", async () => {
  const screen = await loaded();
  await act(() => {
    stream().send("event", { ...clusterEvent(1, "test-cluster", 4), summary: "node-four-commit" });
    stream().send("event", { ...clusterEvent(2, "test-cluster", 3), summary: "node-three-commit" });
  });
  await screen.getByLabelText("节点筛选").selectOptions("4");
  await expect.element(screen.getByText("node-four-commit", { exact: true })).toBeVisible();
  await expect
    .element(screen.getByText("node-three-commit", { exact: true }))
    .not.toBeInTheDocument();
  expect(useCluster.getState().events).toHaveLength(2);
});
