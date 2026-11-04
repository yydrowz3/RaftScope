import { act } from "react";
import { page } from "vitest/browser";
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { admin, mockAPI, renderConsole } from "@/test/helpers";
import { clusterState } from "@/test/fixtures";
import { MockEventSource, stream } from "@/test/stream";

beforeEach(() => {
  localStorage.removeItem("raft-lab-theme");
  mockAPI(admin);
});
afterEach(() => {
  localStorage.removeItem("raft-lab-theme");
  document.documentElement.classList.remove("dark");
  document.documentElement.style.removeProperty("color-scheme");
  vi.unstubAllGlobals();
});
test("theme changes preserve the KV form, session and live event stream", async () => {
  const { screen } = await renderConsole();
  await expect.poll(() => MockEventSource.instances.length).toBeGreaterThan(0);
  await act(() => stream().send("state", clusterState()));
  await expect.element(screen.getByRole("button", { name: "Sign out", exact: true })).toBeVisible();
  await screen.getByRole("textbox", { name: "Key", exact: true }).fill("theme-keeps-key");
  await screen.getByRole("textbox", { name: "Value", exact: true }).fill("theme-keeps-value");
  const connection = stream();
  const instances = MockEventSource.instances.length;
  for (const [label, dark] of [
    ["Dark", true],
    ["Light", false],
  ] as const) {
    await page.getByRole("button", { name: "Choose theme" }).click();
    await expect
      .element(page.getByRole("menuitemradio", { name: label, exact: true }))
      .toBeVisible();
    await page.getByRole("menuitemradio", { name: label, exact: true }).click();
    expect(document.documentElement.classList.contains("dark")).toBe(dark);
    await expect
      .element(screen.getByRole("textbox", { name: "Key", exact: true }))
      .toHaveValue("theme-keeps-key");
    await expect
      .element(screen.getByRole("textbox", { name: "Value", exact: true }))
      .toHaveValue("theme-keeps-value");
    await expect
      .element(screen.getByRole("button", { name: "Sign out", exact: true }))
      .toBeVisible();
    expect(MockEventSource.instances).toHaveLength(instances);
    expect(connection.closed).toBe(false);
  }
});
