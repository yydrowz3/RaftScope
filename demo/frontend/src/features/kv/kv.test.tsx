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
    String(input).startsWith("/api/kv") ? json(success(version)) : original(input, init),
  );
  const screen = await loaded();
  await screen.getByLabelText("键", { exact: true }).fill("hello");
  await screen.getByLabelText("值", { exact: true }).fill("你好");
  await screen.getByRole("button", { name: "提交 Put" }).click();
  await expect.element(screen.getByText("Put 已提交并应用")).toBeVisible();
  expect(
    JSON.parse(String(api.fetcher.mock.calls.find(([url]) => String(url) === "/api/kv")?.[1]?.body))
      .version,
  ).toBe("0");
  await screen.getByLabelText("值", { exact: true }).fill("用户正在编辑的草稿");
  await screen.getByRole("button", { name: "Get 一致性读取" }).click();
  await screen.getByRole("button", { name: "提交 Get" }).click();
  await expect.element(screen.getByText("Get 已提交并应用")).toBeVisible();
  await expect.element(screen.getByLabelText("预期版本")).toHaveValue("0");
  await screen.getByRole("button", { name: "将读取版本填入表单" }).click();
  await expect.element(screen.getByLabelText("预期版本")).toHaveValue("1");
  await screen.getByRole("button", { name: "Put 条件写入" }).click();
  await expect
    .element(screen.getByLabelText("值", { exact: true }))
    .toHaveValue("用户正在编辑的草稿");
  await act(() =>
    stream().send("state", {
      ...clusterState(),
      network: { ...clusterState().network, sent: 200 },
    }),
  );
  await expect
    .element(screen.getByLabelText("值", { exact: true }))
    .toHaveValue("用户正在编辑的草稿");
  version = "2";
  await screen.getByRole("button", { name: "提交 Put" }).click();
  await expect.element(screen.getByText("request-2", { exact: false })).toBeVisible();
  const request = api.fetcher.mock.calls.filter(([url]) => String(url) === "/api/kv").at(-1);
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
    String(input) === "/api/kv" ? json(success("18446744073709551615")) : original(input, init),
  );
  const screen = await loaded();
  await screen.getByLabelText("键", { exact: true }).fill("hello");
  await screen.getByLabelText("预期版本").fill("18446744073709551615");
  await screen.getByRole("button", { name: "提交 Put" }).click();
  await expect.element(screen.getByText("Put 已提交并应用")).toBeVisible();
  expect(
    JSON.parse(String(api.fetcher.mock.calls.find(([url]) => String(url) === "/api/kv")?.[1]?.body))
      .version,
  ).toBe("18446744073709551615");
  await screen.getByLabelText("值", { exact: true }).fill("字".repeat(342));
  await expect.element(screen.getByText("值最多 1024 UTF-8 字节")).toBeVisible();
  await expect.element(screen.getByRole("button", { name: "提交 Put" })).toBeDisabled();
  await screen.getByLabelText("值", { exact: true }).fill("");
  await screen.getByLabelText("预期版本").fill("18446744073709551616");
  await expect.element(screen.getByText("版本不能超过 18446744073709551615")).toBeVisible();
});
for (const [code, label, status] of [
  ["NO_KEY", "键不存在", 404],
  ["VERSION_CONFLICT", "版本冲突", 409],
  ["TIMEOUT", "请求超时", 504],
  ["RATE_LIMITED", "请求限速", 429],
  ["CAPACITY_EXCEEDED", "容量不足", 429],
] as const) {
  test(`separate result: ${code}`, async () => {
    const api = mockAPI(admin),
      original = api.fetcher.getMockImplementation()!;
    api.fetcher.mockImplementation(async (input, init) =>
      String(input).startsWith("/api/kv")
        ? json({ code, message: `服务端 ${code}` }, status)
        : original(input, init),
    );
    const screen = await loaded();
    await screen.getByLabelText("键", { exact: true }).fill("hello");
    await screen.getByRole("button", { name: "提交 Put" }).click();
    await expect.element(screen.getByRole("alert").getByText(label, { exact: true })).toBeVisible();
    expect(
      api.fetcher.mock.calls.filter(([url]) => String(url).startsWith("/api/kv")),
    ).toHaveLength(1);
  });
}
test("unknown write offers a fresh read of the original key without rewriting", async () => {
  const api = mockAPI(admin),
    original = api.fetcher.getMockImplementation()!;
  api.fetcher.mockImplementation(async (input, init) =>
    String(input) === "/api/kv"
      ? json({ code: "WRITE_UNKNOWN", message: "可能已写入，请核对" }, 504)
      : String(input).startsWith("/api/kv?")
        ? json(success())
        : original(input, init),
  );
  const screen = await loaded();
  await screen.getByLabelText("键", { exact: true }).fill("hello");
  await screen.getByRole("button", { name: "提交 Put" }).click();
  await expect.element(screen.getByText("写入结果未知", { exact: true })).toBeVisible();
  await screen.getByLabelText("键", { exact: true }).fill("different-draft");
  await screen.getByRole("button", { name: "重新读取核对" }).click();
  await expect.element(screen.getByText("Get 已提交并应用")).toBeVisible();
  expect(api.fetcher.mock.calls.filter(([url]) => String(url) === "/api/kv")).toHaveLength(1);
  expect(api.fetcher.mock.calls.some(([url]) => String(url) === "/api/kv?key=hello")).toBe(true);
  await act(() => stream().send("reset", clusterState("new-cluster")));
  await expect.element(screen.getByText("Get 已提交并应用")).not.toBeInTheDocument();
});
test("401 clears identity; visitors observe history without issuing reads", async () => {
  const api = mockAPI(admin);
  const screen = await loaded();
  api.setSession(guest);
  await screen.getByLabelText("键", { exact: true }).fill("hello");
  await screen.getByRole("button", { name: "提交 Put" }).click();
  await expect.element(screen.getByText("只读访客", { exact: true })).toBeVisible();
  await expect.element(screen.getByRole("button", { name: "提交 Put" })).toBeDisabled();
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
  expect(api.fetcher.mock.calls.filter(([url]) => String(url).startsWith("/api/kv"))).toHaveLength(
    1,
  );
});

test("a truncated success body preserves write uncertainty", async () => {
  const api = mockAPI(admin),
    original = api.fetcher.getMockImplementation()!;
  api.fetcher.mockImplementation(async (input, init) =>
    String(input) === "/api/kv"
      ? new Response('{"version":', { status: 200 })
      : original(input, init),
  );
  const screen = await loaded();
  await screen.getByLabelText("键", { exact: true }).fill("hello");
  await screen.getByRole("button", { name: "提交 Put" }).click();
  await expect.element(screen.getByText("写入结果未知", { exact: true })).toBeVisible();
  await expect.element(screen.getByRole("button", { name: "重新读取核对" })).toBeVisible();
  expect(api.fetcher.mock.calls.filter(([url]) => String(url) === "/api/kv")).toHaveLength(1);
});
