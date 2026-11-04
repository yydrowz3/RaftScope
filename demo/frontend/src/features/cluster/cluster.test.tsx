import { act } from "react";
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { admin, json, mockAPI, renderConsole } from "@/test/helpers";
import { clusterState } from "@/test/fixtures";
import { MockEventSource, stream } from "@/test/stream";
import type { ClusterState } from "@/types/api";

beforeEach(() => {
  mockAPI();
});
afterEach(() => vi.unstubAllGlobals());
async function loaded(state = clusterState()) {
  const result = await renderConsole();
  await expect.poll(() => MockEventSource.instances.length).toBeGreaterThan(0);
  await act(() => stream().send("state", state));
  return result.screen;
}
test("multiple local leaders, partition, stopped and stale states", async () => {
  const state = clusterState();
  state.nodes[1].role = "leader";
  state.nodes[2].running = false;
  state.network.links[0][1] = state.network.links[1][0] = false;
  const screen = await loaded(state);
  await expect
    .element(
      screen
        .getByRole("article", { name: "节点 0", exact: true })
        .getByText("Leader", { exact: true }),
    )
    .toBeVisible();
  await expect
    .element(
      screen
        .getByRole("article", { name: "节点 1", exact: true })
        .getByText("Leader", { exact: true }),
    )
    .toBeVisible();
  await expect
    .element(
      screen
        .getByRole("article", { name: "节点 2", exact: true })
        .getByText("已停止 · 上次 Follower"),
    )
    .toBeVisible();
  await expect.element(screen.getByRole("button", { name: "恢复链路 0 ↔ 1" })).toBeDisabled();
  await act(() => stream().fail());
  await expect.element(screen.getByText("连接中断 · 数据已过期")).toBeVisible();
});
test("node control waits for SSE and does not optimistically change state", async () => {
  const api = mockAPI(admin);
  const original = api.fetcher.getMockImplementation()!;
  const stopped = clusterState();
  stopped.nodes[0].running = false;
  api.fetcher.mockImplementation(async (input, init) =>
    String(input).endsWith("/nodes/0/stop") ? json(stopped) : original(input, init),
  );
  const screen = await loaded();
  await screen.getByRole("button", { name: "停止节点 0", exact: true }).click();
  await expect.element(screen.getByText("正在操作，等待服务端状态确认…")).toBeVisible();
  await expect
    .element(screen.getByRole("button", { name: "停止节点 0", exact: true }))
    .toBeDisabled();
  await act(() => stream().send("state", stopped));
  await expect
    .element(screen.getByRole("button", { name: "启动节点 0", exact: true }))
    .toBeEnabled();
  await expect.element(screen.getByText("操作已由服务端状态确认")).toBeVisible();
});
test("network errors, symmetric changes and reset confirmation", async () => {
  const api = mockAPI(admin);
  const original = api.fetcher.getMockImplementation()!;
  let fail = true;
  let next: ClusterState = clusterState();
  api.fetcher.mockImplementation(async (input, init) => {
    if (String(input) === "/api/network")
      return fail
        ? json({ code: "SCENARIO_BUSY", message: "演示正在占用控制权" }, 409)
        : json(next);
    if (String(input) === "/api/cluster/reset") return json(clusterState("reset-cluster"));
    return original(input, init);
  });
  const screen = await loaded();
  await screen.getByRole("button", { name: "断开链路 0 ↔ 1" }).click();
  await expect.element(screen.getByRole("alert")).toHaveTextContent("演示正在占用控制权");
  fail = false;
  next.network.links[0][1] = next.network.links[1][0] = false;
  await screen.getByRole("button", { name: "断开链路 0 ↔ 1" }).click();
  await expect
    .poll(() => api.fetcher.mock.calls.filter(([url]) => String(url) === "/api/network").length)
    .toBe(2);
  const body = JSON.parse(
    String(
      api.fetcher.mock.calls.filter(([url]) => String(url) === "/api/network").at(-1)?.[1]?.body,
    ),
  );
  expect(body.links[0][1]).toBe(false);
  expect(body.links[1][0]).toBe(false);
  await act(() => stream().send("state", next));
  await expect.element(screen.getByRole("button", { name: "恢复链路 0 ↔ 1" })).toBeEnabled();
  await screen.getByRole("button", { name: "重置集群", exact: true }).click();
  await screen.getByRole("button", { name: "取消", exact: true }).click();
  expect(
    api.fetcher.mock.calls.filter(([url]) => String(url) === "/api/cluster/reset"),
  ).toHaveLength(0);
  await screen.getByRole("button", { name: "重置集群", exact: true }).click();
  await screen.getByRole("button", { name: "确认清空并重置" }).click();
  await expect
    .poll(
      () => api.fetcher.mock.calls.filter(([url]) => String(url) === "/api/cluster/reset").length,
    )
    .toBe(1);
  await act(() => stream().send("reset", clusterState("reset-cluster")));
  await expect.element(screen.getByRole("dialog")).not.toBeInTheDocument();
  await expect.element(screen.getByText("reset-cluster", { exact: true })).toBeVisible();
});
test("scenario exclusivity retains reset while disabling manual controls", async () => {
  mockAPI(admin);
  const state = clusterState();
  state.scenario.status = "running";
  const screen = await loaded(state);
  await expect
    .element(screen.getByRole("button", { name: "停止节点 0", exact: true }))
    .toBeDisabled();
  await expect.element(screen.getByRole("button", { name: "重置集群", exact: true })).toBeEnabled();
});

test("five nodes expose ten links, high node IDs and full-network restoration", async () => {
  const api = mockAPI(admin);
  const original = api.fetcher.getMockImplementation()!;
  api.fetcher.mockImplementation(async (input, init) =>
    String(input).startsWith("/api/nodes/") || String(input) === "/api/network"
      ? json(clusterState())
      : original(input, init),
  );
  const screen = await loaded();
  expect(document.querySelectorAll("article[aria-label^='节点 ']")).toHaveLength(5);
  expect(document.querySelectorAll("svg[aria-labelledby='topology-title'] circle")).toHaveLength(5);
  expect(
    document.querySelector("[aria-label='链路控制']")?.querySelectorAll("button"),
  ).toHaveLength(10);
  await expect.element(screen.getByText("5 / 5 在线", { exact: true })).toBeVisible();
  for (const id of [3, 4]) {
    await screen.getByRole("button", { name: `停止节点 ${id}`, exact: true }).click();
    const stopped = clusterState();
    stopped.nodes[id].running = false;
    await act(() => stream().send("state", stopped));
    await expect
      .element(screen.getByRole("button", { name: `启动节点 ${id}`, exact: true }))
      .toBeEnabled();
    await screen.getByRole("button", { name: `启动节点 ${id}`, exact: true }).click();
    await act(() => stream().send("state", clusterState()));
    await expect
      .element(screen.getByRole("button", { name: `停止节点 ${id}`, exact: true }))
      .toBeEnabled();
  }
  await screen.getByRole("button", { name: "断开链路 3 ↔ 4" }).click();
  const sentLinks = () =>
    JSON.parse(
      String(
        api.fetcher.mock.calls.filter(([url]) => String(url) === "/api/network").at(-1)?.[1]?.body,
      ),
    ).links as boolean[][];
  await expect
    .poll(() => api.fetcher.mock.calls.filter(([url]) => String(url) === "/api/network").length)
    .toBe(1);
  expect(sentLinks()).toHaveLength(5);
  expect(sentLinks()[3][4]).toBe(false);
  expect(sentLinks()[4][3]).toBe(false);
  const partitioned = clusterState();
  partitioned.network.links[3][4] = partitioned.network.links[4][3] = false;
  await act(() => stream().send("state", partitioned));
  await expect.element(screen.getByRole("button", { name: "恢复链路 3 ↔ 4" })).toBeEnabled();
  await screen.getByRole("button", { name: "恢复全部连通", exact: true }).click();
  await expect
    .poll(() => api.fetcher.mock.calls.filter(([url]) => String(url) === "/api/network").length)
    .toBe(2);
  expect(sentLinks()).toEqual(Array.from({ length: 5 }, () => Array<boolean>(5).fill(true)));
  await act(() => stream().send("state", clusterState()));
  await expect.element(screen.getByRole("button", { name: "断开链路 3 ↔ 4" })).toBeEnabled();
});

test("topology and filters follow the received membership", async () => {
  const state = clusterState();
  state.nodes = state.nodes.slice(0, 4);
  state.network.links = state.network.links.slice(0, 4).map((row) => row.slice(0, 4));
  const screen = await loaded(state);
  expect(document.querySelectorAll("svg[aria-labelledby='topology-title'] circle")).toHaveLength(4);
  expect(
    document.querySelector("[aria-label='链路控制']")?.querySelectorAll("button"),
  ).toHaveLength(6);
  await expect.element(screen.getByText("4 / 4 在线", { exact: true })).toBeVisible();
  expect(
    Array.from(
      document.querySelector<HTMLSelectElement>("select[aria-label='节点筛选']")!.options,
    ).map((option) => option.value),
  ).toEqual(["all", "cluster", "0", "1", "2", "3"]);
});
