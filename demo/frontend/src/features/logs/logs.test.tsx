import { act } from "react";
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { page } from "vitest/browser";
import { mockAPI, renderConsole } from "@/test/helpers";
import { clusterState } from "@/test/fixtures";
import { MockEventSource, stream } from "@/test/stream";
import { useCluster } from "@/stores/cluster";
import type { ClusterState } from "@/types/api";

beforeEach(() => mockAPI());
afterEach(() => vi.unstubAllGlobals());
async function loaded(state: ClusterState) {
  const result = await renderConsole();
  await expect.poll(() => MockEventSource.instances.length).toBeGreaterThan(0);
  await act(() => stream().send("state", state));
  return result.screen;
}
test("global indices distinguish append, commit, apply and actual snapshots", async () => {
  const state = clusterState();
  state.nodes[0].lastApplied = 1;
  const snapshot = state.nodes[1];
  snapshot.snapshotIndex = 2;
  snapshot.snapshotTerm = 4;
  snapshot.firstLogIndex = 3;
  snapshot.logs = snapshot.logs.slice(2);
  const screen = await loaded(state);
  await expect
    .element(screen.getByRole("button", { name: "节点 0 日志 1 已应用", exact: true }))
    .toBeVisible();
  await expect
    .element(screen.getByRole("button", { name: "节点 0 日志 2 已提交", exact: true }))
    .toBeVisible();
  await expect
    .element(screen.getByRole("button", { name: "节点 0 日志 3 未提交", exact: true }))
    .toBeVisible();
  await expect.element(screen.getByText("快照边界 2", { exact: true })).toBeVisible();
  expect(document.querySelectorAll('[aria-label="日志表滚动区域"] tbody tr')).toHaveLength(3);
  await screen.getByRole("button", { name: "节点 0 日志 2 已提交", exact: true }).click();
  await expect.element(screen.getByRole("region", { name: "已选日志" })).toBeVisible();
  await act(() => stream().send("reset", clusterState("new")));
  expect(useCluster.getState().selectedLog).toBeNull();
  await expect.element(screen.getByRole("region", { name: "已选日志" })).not.toBeInTheDocument();
});
test("100-entry truncation, compaction selection cleanup and narrow layout", async () => {
  await page.viewport(390, 844);
  try {
    const state = clusterState();
    state.nodes[0].lastLogIndex = 110;
    state.nodes[0].logs = Array.from({ length: 100 }, (_, i) => ({
      index: i + 11,
      term: 4,
      internal: false,
      summary: "已复制的用户请求",
    }));
    const screen = await loaded(state);
    await expect
      .element(
        screen.getByText("每节点仅展示最近 100 条日志；更早日志展示已截断，压缩以快照边界为准。"),
      )
      .toBeVisible();
    expect(document.documentElement.scrollWidth).toBeLessThanOrEqual(390);
    expect(
      document.querySelectorAll('[aria-label="日志表滚动区域"] button[aria-label^="节点 0 日志"]'),
    ).toHaveLength(100);
    const viewport = document.querySelector<HTMLElement>('[aria-label="日志表滚动区域"]')!;
    expect(viewport.scrollWidth).toBeGreaterThan(viewport.clientWidth);
    expect(viewport.scrollHeight).toBeGreaterThan(viewport.clientHeight);
    viewport.scrollTop = viewport.scrollHeight;
    const header = viewport.querySelector("thead th")!;
    await expect
      .poll(() =>
        Math.abs(header.getBoundingClientRect().top - viewport.getBoundingClientRect().top),
      )
      .toBeLessThan(3);
    // A newer snapshot invalidates a selection even without changing clusterId.
    await act(() => useCluster.getState().selectLog({ nodeId: 0, index: 11 }));
    state.nodes[0].snapshotIndex = 110;
    state.nodes[0].firstLogIndex = 111;
    state.nodes[0].logs = [];
    await act(() => stream().send("state", { ...state }));
    await expect.poll(() => useCluster.getState().selectedLog).toBeNull();
  } finally {
    await page.viewport(1280, 900);
  }
});
