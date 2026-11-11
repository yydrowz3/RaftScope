import { requestPath } from "@/test/helpers";
import { act } from "react";
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { page } from "vitest/browser";
import i18n, { languageStorageKey, localizedMessage, readLanguage, setLanguage } from "./index";
import en from "./en.json";
import zh from "./zh-CN.json";
import ja from "./ja.json";
import { admin, json, mockAPI, renderConsole } from "@/test/helpers";
import { clusterEvent, clusterState } from "@/test/fixtures";
import { MockEventSource, stream } from "@/test/stream";
import { useCluster } from "@/stores/cluster";

beforeEach(() => {
  localStorage.removeItem(languageStorageKey);
  mockAPI(admin);
});
afterEach(() => {
  localStorage.removeItem(languageStorageKey);
  void i18n.changeLanguage("en");
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

test("catalogs have identical keys and interpolation parameters", () => {
  const parameters = (text: string) =>
    [...text.matchAll(/{{\s*(\w+)\s*}}/g)].map((match) => match[1]).sort();
  for (const catalog of [zh, ja]) {
    expect(Object.keys(catalog).sort()).toEqual(Object.keys(en).sort());
    for (const key of Object.keys(en) as (keyof typeof en)[]) {
      expect(catalog[key], key).toBeTruthy();
      expect(parameters(catalog[key]), key).toEqual(parameters(en[key]));
    }
  }
});

test("language preference defaults, invalid storage and unavailable storage", async () => {
  expect(readLanguage()).toBe("en");
  localStorage.setItem(languageStorageKey, "fr");
  expect(readLanguage()).toBe("en");
  localStorage.setItem(languageStorageKey, "ja");
  expect(readLanguage()).toBe("ja");
  vi.spyOn(Storage.prototype, "getItem").mockImplementation(() => {
    throw Error("blocked");
  });
  vi.spyOn(Storage.prototype, "setItem").mockImplementation(() => {
    throw Error("blocked");
  });
  expect(readLanguage()).toBe("en");
  await act(() => setLanguage("zh-CN"));
  expect(i18n.language).toBe("zh-CN");
});

test("known messages use English fallback and unknown or legacy messages retain raw text", async () => {
  await act(() => setLanguage("ja"));
  expect(localizedMessage(undefined, "legacy message")).toBe("legacy message");
  expect(localizedMessage({ key: "future.message" }, "future fallback")).toBe("future fallback");
  expect(
    localizedMessage({
      key: "backend.reason.step-timeout",
      params: { stepKey: "backend.step.snapshot-batch", batch: 3 },
    }),
  ).toBe("ステップがタイムアウトしました：スナップショット作成：バッチ 3（最大 24 回の書き込み）");
  const key = "backend.event.node-started";
  const translated = i18n.getResource("ja", "translation", key);
  delete (i18n.getResourceBundle("ja", "translation") as Record<string, string>)[key];
  try {
    expect(localizedMessage({ key, params: { node: 4 } })).toBe("Node 4 started");
  } finally {
    i18n.addResource("ja", "translation", key, translated);
  }
});

test("switching languages translates cached events, errors and validation while preserving state", async () => {
  await page.viewport(1280, 900);
  const api = mockAPI(admin),
    original = api.fetcher.getMockImplementation()!;
  api.fetcher.mockImplementation(async (input, init) =>
    requestPath(input) === "/api/kv"
      ? json({ code: "VERSION_CONFLICT", message: "服务端原文" }, 409)
      : original(input, init),
  );
  const { screen } = await renderConsole();
  await expect.poll(() => MockEventSource.instances.length).toBeGreaterThan(0);
  const state = clusterState();
  state.scenario = {
    runId: "completed-run",
    id: "snapshot-catchup",
    name: "旧名称",
    status: "failed",
    step: "旧步骤",
    stepMessage: { key: "backend.step.snapshot-batch", params: { batch: 2 } },
    stepIndex: 3,
    totalSteps: 7,
    progress: 0.4,
    reason: "旧原因",
    reasonMessage: {
      key: "backend.reason.step-timeout",
      params: { stepKey: "backend.step.snapshot-batch", batch: 2 },
    },
  };
  await act(() => {
    stream().send("state", state);
    stream().send("event", {
      ...clusterEvent(1),
      message: { key: "backend.event.node-started", params: { node: 4 } },
    });
  });
  await screen.getByLabelText("Key", { exact: true }).fill("draft-key");
  await screen.getByLabelText("Value", { exact: true }).fill("値 / 中文 / value");
  await screen.getByRole("button", { name: "Submit Put", exact: true }).click();
  await expect
    .element(screen.getByText("Version conflict. Read again before updating.", { exact: true }))
    .toBeVisible();
  await screen.getByLabelText("Expected version").fill("01");
  await expect
    .element(
      screen.getByText("Version must be a decimal string without signs or leading zeros", {
        exact: true,
      }),
    )
    .toBeVisible();
  await screen.getByRole("button", { name: "Node 0 log 1: Applied", exact: true }).click();
  await screen.getByLabelText("Filter by node").selectOptions("0");
  const connection = stream(),
    count = MockEventSource.instances.length;
  const events = useCluster.getState().events,
    selected = useCluster.getState().selectedLog;
  for (const [trigger, choice, lang, keyLabel, valueLabel, error, step, event, validation] of [
    [
      "Choose language",
      "简体中文",
      "zh-CN",
      "键",
      "值",
      "版本冲突，请重新读取",
      "制造快照：第 2 批（最多 24 次写入）",
      "节点 4 已启动",
      "版本必须是规范十进制字符串，不含符号或前导零",
    ],
    [
      "选择语言",
      "日本語",
      "ja",
      "キー",
      "値",
      "バージョンが競合しています。再読み取りしてください",
      "スナップショット作成：バッチ 2（最大 24 回の書き込み）",
      "ノード 4 を起動しました",
      "バージョンは符号や先頭のゼロを含まない十進文字列にしてください",
    ],
  ]) {
    await page.getByRole("button", { name: trigger }).click();
    await page.getByRole("menuitemradio", { name: choice, exact: true }).click();
    await expect.poll(() => document.documentElement.lang).toBe(lang);
    expect(document.title).toBe("RaftScope");
    await expect
      .element(screen.getByRole("link", { name: "RaftScope", exact: true }))
      .toBeVisible();
    await expect
      .element(
        screen.getByRole("heading", { name: i18n.t("Make consensus visible."), exact: true }),
      )
      .toBeVisible();
    await expect.element(screen.getByText(error, { exact: true })).toBeVisible();
    await expect.element(screen.getByText(step, { exact: true })).toBeVisible();
    await expect.element(screen.getByText(event, { exact: true })).toBeVisible();
    await expect.element(screen.getByText(validation, { exact: true })).toBeVisible();
    await expect.element(screen.getByLabelText(keyLabel, { exact: true })).toHaveValue("draft-key");
    await expect
      .element(screen.getByLabelText(valueLabel, { exact: true }))
      .toHaveValue("値 / 中文 / value");
    expect(localStorage.getItem(languageStorageKey)).toBe(lang);
    expect(MockEventSource.instances).toHaveLength(count);
    expect(connection.closed).toBe(false);
    expect(useCluster.getState().events).toBe(events);
    expect(useCluster.getState().selectedLog).toBe(selected);
  }
  await expect
    .element(screen.getByRole("button", { name: "ログアウト", exact: true }))
    .toBeVisible();
  await expect.element(screen.getByLabelText("ノードで絞り込み")).toHaveValue("0");
  expect(document.title).toBe("RaftScope");
});
