import { requestPath } from "@/test/helpers";
import { act } from "react";
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { admin, guest, json, mockAPI, renderConsole } from "@/test/helpers";
import { clusterState } from "@/test/fixtures";
import { MockEventSource, stream } from "@/test/stream";
import type { ScenarioId, ScenarioState, ScenarioStatus } from "@/types/api";

beforeEach(() => mockAPI());
afterEach(() => vi.unstubAllGlobals());
const names = [
  "Election and replication",
  "Leader failover",
  "Network partition",
  "Snapshot catch-up",
];
const ids: ScenarioId[] = [
  "election-replication",
  "leader-failover",
  "network-partition",
  "snapshot-catchup",
];
function runState(status: ScenarioStatus = "running"): ScenarioState {
  return {
    runId: "run-one",
    id: "snapshot-catchup",
    name: "Snapshot catch-up",
    status,
    step: "等待真实 InstallSnapshot 与状态机安装",
    stepIndex: 5,
    totalSteps: 7,
    progress: 0.57,
    reason: null,
  };
}
async function loaded(scenario?: ScenarioState) {
  const result = await renderConsole();
  await expect.poll(() => MockEventSource.instances.length).toBeGreaterThan(0);
  const state = clusterState();
  if (scenario) state.scenario = scenario;
  await act(() => stream().send("state", state));
  return result.screen;
}
test("visitors observe real progress but cannot start or cancel", async () => {
  const api = mockAPI(guest);
  const screen = await loaded(runState());
  for (const name of names)
    await expect
      .element(screen.getByRole("button", { name: `Run ${name}`, exact: true }))
      .toBeDisabled();
  await expect
    .element(screen.getByRole("button", { name: "Cancel and recover", exact: true }))
    .toBeDisabled();
  await expect
    .element(screen.getByRole("progressbar", { name: "Experiment progress" }))
    .toHaveAttribute("aria-valuenow", "57");
  await expect
    .element(screen.getByText("等待真实 InstallSnapshot 与状态机安装", { exact: true }))
    .toBeVisible();
  expect(
    api.fetcher.mock.calls.filter(([url]) => requestPath(url).startsWith("/api/scenarios")),
  ).toHaveLength(0);
});
for (let i = 0; i < ids.length; i++) {
  test(`admin starts ${ids[i]} and waits for SSE state`, async () => {
    const api = mockAPI(admin);
    const original = api.fetcher.getMockImplementation()!;
    api.fetcher.mockImplementation(async (input, init) =>
      requestPath(input) === "/api/scenarios"
        ? json({ ...runState(), id: ids[i] })
        : original(input, init),
    );
    const screen = await loaded();
    await screen.getByRole("button", { name: `Run ${names[i]}`, exact: true }).click();
    await expect
      .poll(
        () =>
          api.fetcher.mock.calls.filter(([url]) => requestPath(url) === "/api/scenarios").length,
      )
      .toBe(1);
    const call = api.fetcher.mock.calls.find(([url]) => requestPath(url) === "/api/scenarios")!;
    expect(call[1]?.method).toBe("POST");
    expect(JSON.parse(String(call[1]?.body)).id).toBe(ids[i]);
    await expect
      .element(screen.getByRole("progressbar", { name: "Experiment progress" }))
      .not.toBeInTheDocument();
    await act(() =>
      stream().send("reset", {
        ...clusterState("new-run-cluster"),
        scenario: { ...runState(), id: ids[i] },
      }),
    );
    await expect
      .element(screen.getByRole("progressbar", { name: "Experiment progress" }))
      .toBeVisible();
    await expect
      .element(screen.getByRole("button", { name: "Submit Put", exact: true }))
      .toBeDisabled();
    await expect
      .element(screen.getByRole("button", { name: "Stop node 0", exact: true }))
      .toBeDisabled();
    await expect
      .element(screen.getByRole("button", { name: "Reset cluster", exact: true }))
      .toBeEnabled();
  });
}
test("cancel remains in recovery until SSE confirms completion", async () => {
  const api = mockAPI(admin);
  const original = api.fetcher.getMockImplementation()!;
  api.fetcher.mockImplementation(async (input, init) =>
    requestPath(input) === "/api/scenarios/current"
      ? json(runState("cancelled"))
      : original(input, init),
  );
  const screen = await loaded(runState());
  await screen.getByRole("button", { name: "Cancel and recover", exact: true }).click();
  await expect
    .poll(() =>
      api.fetcher.mock.calls.some(
        ([url, init]) => requestPath(url) === "/api/scenarios/current" && init?.method === "DELETE",
      ),
    )
    .toBe(true);
  await act(() => stream().send("state", { ...clusterState(), scenario: runState("cancelling") }));
  await expect
    .element(screen.getByText("Cancelling and recovering", { exact: true }))
    .toBeVisible();
  await expect
    .element(screen.getByRole("button", { name: "Submit Put", exact: true }))
    .toBeDisabled();
  await act(() =>
    stream().send("state", {
      ...clusterState(),
      scenario: { ...runState("cancelled"), reason: "网络与Node已恢复，保留Committed数据" },
    }),
  );
  await expect.element(screen.getByText("Cancelled", { exact: true })).toBeVisible();
  await expect
    .element(screen.getByRole("button", { name: "Run Election and replication", exact: true }))
    .toBeEnabled();
});
test("failure reasons and request errors stay separate from fake completion", async () => {
  const api = mockAPI(admin);
  const original = api.fetcher.getMockImplementation()!;
  api.fetcher.mockImplementation(async (input, init) =>
    requestPath(input) === "/api/scenarios"
      ? json({ code: "SCENARIO_BUSY", message: "另一个Administrator已启动演示" }, 409)
      : original(input, init),
  );
  const screen = await loaded({ ...runState("failed"), reason: "步骤超时：等待安装快照" });
  await expect.element(screen.getByText("步骤超时：等待安装快照", { exact: true })).toBeVisible();
  await screen.getByRole("button", { name: "Run Network partition", exact: true }).click();
  await expect
    .element(
      screen.getByText(
        "Request unconfirmed: An experiment owns cluster control. Check the live run status.",
        {
          exact: true,
        },
      ),
    )
    .toBeVisible();
});
test("logout changes permissions without stopping the shared run", async () => {
  const api = mockAPI(admin);
  const screen = await loaded(runState());
  await screen.getByRole("button", { name: "Sign out", exact: true }).click();
  await expect.element(screen.getByText("Read-only visitor", { exact: true })).toBeVisible();
  await expect.element(screen.getByText("Running", { exact: true })).toBeVisible();
  await expect
    .element(screen.getByRole("button", { name: "Cancel and recover", exact: true }))
    .toBeDisabled();
  expect(
    api.fetcher.mock.calls.filter(([url]) => requestPath(url).includes("/scenarios/current")),
  ).toHaveLength(0);
});
