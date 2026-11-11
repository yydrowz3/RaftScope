import { requestPath } from "@/test/helpers";
import { act } from "react";
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { admin, guest, json, mockAPI, renderConsole } from "@/test/helpers";
import { clusterState } from "@/test/fixtures";
import { MockEventSource, stream } from "@/test/stream";
import { validateKey, validateValue, validateVersion } from "./validation";
import type { ClusterState } from "@/types/api";

beforeEach(() => mockAPI());
afterEach(() => vi.unstubAllGlobals());
const success = (version = "1") => ({
  clusterId: "test-cluster",
  requestId: `request-${version}`,
  key: "hello",
  value: "你好",
  version,
  durationMs: 17,
});
async function loaded(state: ClusterState = clusterState()) {
  const { screen } = await renderConsole();
  await expect.poll(() => MockEventSource.instances.length).toBeGreaterThan(0);
  await act(() => stream().send("state", state));
  return screen;
}
test("create, read, explicit version fill and conditional update preserve drafts", async () => {
  const api = mockAPI(admin),
    original = api.fetcher.getMockImplementation()!;
  let version = "1";
  api.fetcher.mockImplementation(async (input, init) =>
    requestPath(input).startsWith("/api/kv") ? json(success(version)) : original(input, init),
  );
  const screen = await loaded();
  await screen.getByLabelText("Key", { exact: true }).fill("hello");
  await screen.getByLabelText("Value", { exact: true }).fill("你好");
  await screen.getByRole("button", { name: "Submit Put" }).click();
  await expect.element(screen.getByText("Put committed and applied")).toBeVisible();
  expect(
    JSON.parse(
      String(api.fetcher.mock.calls.find(([url]) => requestPath(url) === "/api/kv")?.[1]?.body),
    ).version,
  ).toBe("0");
  await screen.getByLabelText("Value", { exact: true }).fill("用户正在编辑的草稿");
  await screen.getByRole("button", { name: "Get consistent read" }).click();
  await screen.getByRole("button", { name: "Submit Get" }).click();
  await expect.element(screen.getByText("Get committed and applied")).toBeVisible();
  await expect.element(screen.getByLabelText("Expected version")).toHaveValue("0");
  await screen.getByRole("button", { name: "Use the read version in the form" }).click();
  await expect.element(screen.getByLabelText("Expected version")).toHaveValue("1");
  await screen.getByRole("button", { name: "Put conditional write" }).click();
  await expect
    .element(screen.getByLabelText("Value", { exact: true }))
    .toHaveValue("用户正在编辑的草稿");
  await act(() =>
    stream().send("state", {
      ...clusterState(),
      network: { ...clusterState().network, sent: 200 },
    }),
  );
  await expect
    .element(screen.getByLabelText("Value", { exact: true }))
    .toHaveValue("用户正在编辑的草稿");
  version = "2";
  await screen.getByRole("button", { name: "Submit Put" }).click();
  await expect.element(screen.getByText("request-2", { exact: false })).toBeVisible();
  const request = api.fetcher.mock.calls.filter(([url]) => requestPath(url) === "/api/kv").at(-1);
  expect(JSON.parse(String(request?.[1]?.body)).version).toBe("1");
});
test("canonical uint64 versions and UTF-8 limits", async () => {
  expect(validateVersion("18446744073709551615")).toBeUndefined();
  for (const value of ["18446744073709551616", "01", "+1", "-1", "1.0", ""])
    expect(validateVersion(value)).toBeDefined();
  expect(validateKey("字".repeat(85))).toBeUndefined();
  expect(validateKey("字".repeat(86))).toBeDefined();
  expect(validateValue("字".repeat(341))).toBeUndefined();
  expect(validateValue("字".repeat(342))).toBeDefined();
  const api = mockAPI(admin),
    original = api.fetcher.getMockImplementation()!;
  api.fetcher.mockImplementation(async (input, init) =>
    requestPath(input) === "/api/kv"
      ? json(success("18446744073709551615"))
      : original(input, init),
  );
  const screen = await loaded();
  await screen.getByLabelText("Key", { exact: true }).fill("hello");
  await screen.getByLabelText("Expected version").fill("18446744073709551615");
  await screen.getByRole("button", { name: "Submit Put" }).click();
  await expect.element(screen.getByText("Put committed and applied")).toBeVisible();
  expect(
    JSON.parse(
      String(api.fetcher.mock.calls.find(([url]) => requestPath(url) === "/api/kv")?.[1]?.body),
    ).version,
  ).toBe("18446744073709551615");
  await screen.getByLabelText("Value", { exact: true }).fill("字".repeat(342));
  await expect.element(screen.getByText("Values must not exceed 1024 UTF-8 bytes")).toBeVisible();
  await expect.element(screen.getByRole("button", { name: "Submit Put" })).toBeDisabled();
  await screen.getByLabelText("Value", { exact: true }).fill("");
  await screen.getByLabelText("Expected version").fill("18446744073709551616");
  await expect
    .element(screen.getByText("Version must not exceed 18446744073709551615"))
    .toBeVisible();
});
for (const [code, label, status] of [
  ["NO_KEY", "Key not found", 404],
  ["VERSION_CONFLICT", "Version conflict", 409],
  ["TIMEOUT", "Request timed out", 504],
  ["RATE_LIMITED", "Rate limited", 429],
  ["CAPACITY_EXCEEDED", "Capacity exceeded", 429],
] as const) {
  test(`separate result: ${code}`, async () => {
    const api = mockAPI(admin),
      original = api.fetcher.getMockImplementation()!;
    api.fetcher.mockImplementation(async (input, init) =>
      requestPath(input).startsWith("/api/kv")
        ? json({ code, message: `服务端 ${code}` }, status)
        : original(input, init),
    );
    const screen = await loaded();
    await screen.getByLabelText("Key", { exact: true }).fill("hello");
    await screen.getByRole("button", { name: "Submit Put" }).click();
    await expect.element(screen.getByRole("alert").getByText(label, { exact: true })).toBeVisible();
    expect(
      api.fetcher.mock.calls.filter(([url]) => requestPath(url).startsWith("/api/kv")),
    ).toHaveLength(1);
  });
}
test("unknown write offers a fresh read of the original key without rewriting", async () => {
  const api = mockAPI(admin),
    original = api.fetcher.getMockImplementation()!;
  api.fetcher.mockImplementation(async (input, init) =>
    requestPath(input) === "/api/kv"
      ? json({ code: "WRITE_UNKNOWN", message: "可能已写入，请核对" }, 504)
      : requestPath(input).startsWith("/api/kv?")
        ? json(success())
        : original(input, init),
  );
  const screen = await loaded();
  await screen.getByLabelText("Key", { exact: true }).fill("hello");
  await screen.getByRole("button", { name: "Submit Put" }).click();
  await expect.element(screen.getByText("Write outcome unknown", { exact: true })).toBeVisible();
  await screen.getByLabelText("Key", { exact: true }).fill("different-draft");
  await screen.getByRole("button", { name: "Read again to verify" }).click();
  await expect.element(screen.getByText("Get committed and applied")).toBeVisible();
  expect(api.fetcher.mock.calls.filter(([url]) => requestPath(url) === "/api/kv")).toHaveLength(1);
  expect(api.fetcher.mock.calls.some(([url]) => requestPath(url) === "/api/kv?key=hello")).toBe(
    true,
  );
  await act(() => stream().send("reset", clusterState("new-cluster")));
  await expect.element(screen.getByText("Get committed and applied")).not.toBeInTheDocument();
});
test("401 clears identity; visitors observe history without issuing reads", async () => {
  const api = mockAPI(admin);
  const screen = await loaded();
  api.setSession(guest);
  await screen.getByLabelText("Key", { exact: true }).fill("hello");
  await screen.getByRole("button", { name: "Submit Put" }).click();
  await expect.element(screen.getByText("Read-only visitor", { exact: true })).toBeVisible();
  await expect.element(screen.getByRole("button", { name: "Submit Put" })).toBeDisabled();
  const state = clusterState();
  state.recentOperations = [
    {
      clusterId: state.clusterId,
      requestId: "shared",
      time: "2026-11-04T00:00:00Z",
      operation: "put",
      key: "shared-key",
      durationMs: 42,
      result: { value: "公开结果", version: "9007199254740993" },
      error: null,
    },
  ];
  await act(() => stream().send("state", state));
  await expect.element(screen.getByText("shared-key", { exact: true })).toBeVisible();
  await expect.element(screen.getByText("公开结果", { exact: true })).toBeVisible();
  expect(
    api.fetcher.mock.calls.filter(([url]) => requestPath(url).startsWith("/api/kv")),
  ).toHaveLength(1);
});

test("a truncated success body preserves write uncertainty", async () => {
  const api = mockAPI(admin),
    original = api.fetcher.getMockImplementation()!;
  api.fetcher.mockImplementation(async (input, init) =>
    requestPath(input) === "/api/kv"
      ? new Response('{"version":', { status: 200 })
      : original(input, init),
  );
  const screen = await loaded();
  await screen.getByLabelText("Key", { exact: true }).fill("hello");
  await screen.getByRole("button", { name: "Submit Put" }).click();
  await expect.element(screen.getByText("Write outcome unknown", { exact: true })).toBeVisible();
  await expect.element(screen.getByRole("button", { name: "Read again to verify" })).toBeVisible();
  expect(api.fetcher.mock.calls.filter(([url]) => requestPath(url) === "/api/kv")).toHaveLength(1);
});
