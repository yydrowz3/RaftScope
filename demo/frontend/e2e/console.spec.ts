import { test, expect, type Page } from "@playwright/test";
import type { ClusterState } from "../src/types/api.ts";

const backendOrigin = "http://localhost:18080";

async function live(page: Page) {
  await expect(page.getByText("Live connection", { exact: true })).toBeVisible();
}
async function clusterId(page: Page) {
  return page.getByLabel("Cluster overview").locator("code").innerText();
}
async function login(page: Page) {
  await page.goto("/");
  await live(page);
  await page.getByRole("button", { name: "Administrator sign in", exact: true }).click();
  // evaluate avoids including the password in fill() diagnostic call logs.
  await page.getByLabel("Administrator password").evaluate((element, password) => {
    const input = element as HTMLInputElement;
    Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, "value")!.set!.call(
      input,
      password,
    );
    input.dispatchEvent(new Event("input", { bubbles: true }));
  }, process.env.DEMO_E2E_PASSWORD!);
  await page.getByRole("button", { name: "Sign in", exact: true }).click();
  await expect(page.getByRole("button", { name: "Sign out", exact: true })).toBeVisible();
}
async function reset(page: Page) {
  const old = await clusterId(page);
  await page.getByRole("button", { name: "Reset cluster", exact: true }).click();
  await page.getByRole("button", { name: "Confirm clear and reset" }).click();
  await expect.poll(() => clusterId(page)).not.toBe(old);
  await expect(page.getByRole("dialog")).toHaveCount(0);
}
async function state(page: Page): Promise<ClusterState> {
  const response = await page.request.get(`${backendOrigin}/api/state`);
  expect(response.status()).toBe(200);
  return response.json();
}

test("admin KV and node controls stream to an isolated anonymous viewer; reconnect and reset", async ({
  page: admin,
  browser,
  baseURL,
}) => {
  const viewerContext = await browser.newContext({ baseURL });
  try {
    const viewer = await viewerContext.newPage();
    const apiRequests: string[] = [];
    viewer.on("request", (request) => {
      if (new URL(request.url()).pathname.startsWith("/api/")) apiRequests.push(request.url());
    });
    await viewer.goto("/");
    await live(viewer);
    expect(apiRequests).toContain(`${backendOrigin}/api/events`);
    await expect.poll(() => apiRequests.includes(`${backendOrigin}/api/auth/session`)).toBe(true);
    expect(apiRequests.every((url) => new URL(url).origin === backendOrigin)).toBe(true);
    expect((await state(viewer)).nodes.map((n) => n.id)).toEqual([0, 1, 2, 3, 4]);
    await expect(viewer.getByLabel("Link controls").getByRole("button")).toHaveCount(10);
    if (process.env.DEMO_E2E_STATIC === "true") {
      // Built assets and API are on separate origins; browsers call the API directly.
      expect((await viewer.request.get(`${backendOrigin}/`)).status()).toBe(404);
      const html = await (await viewer.request.get("/")).text();
      expect(html).toContain("/assets/");
      expect(html).not.toContain("/@vite/client");
      expect((await viewer.request.get("/assets/missing.js")).status()).toBe(404);
      expect((await viewer.request.get(`${backendOrigin}/api/missing`)).status()).toBe(404);
      await viewer.goto("/about");
      await expect(viewer.getByRole("main")).toBeVisible();
      await viewer.goto("/");
      await live(viewer);
    }
    await expect(viewer.getByRole("button", { name: "Submit Put" })).toBeDisabled();
    for (const [method, path, data] of [
      ["GET", "/api/kv?key=e2e", undefined],
      ["PUT", "/api/kv", { key: "e2e", value: "forbidden", version: "0" }],
      ["POST", "/api/nodes/0/stop", undefined],
      [
        "PUT",
        "/api/network",
        {
          links: Array.from({ length: 5 }, () => Array<boolean>(5).fill(true)),
        },
      ],
      ["POST", "/api/cluster/reset", undefined],
      ["POST", "/api/scenarios", { id: "election-replication" }],
      ["DELETE", "/api/scenarios/current", undefined],
    ] as const) {
      const response = await viewer.request.fetch(`${backendOrigin}${path}`, { method, data });
      expect(response.status()).toBe(401);
      expect((await response.json()).code).toBe("UNAUTHORIZED");
    }
    await login(admin);
    await admin.reload();
    await live(admin);
    await expect(admin.getByRole("button", { name: "Sign out", exact: true })).toBeVisible();
    if (process.env.DEMO_E2E_STATIC === "true") {
      const domains = (await admin.context().cookies()).map((cookie) => cookie.domain);
      expect(domains).toEqual(["localhost"]);
    }
    await reset(admin);
    await expect.poll(() => clusterId(viewer)).toBe(await clusterId(admin));
    const kv = admin.getByRole("region", { name: "KV workbench", exact: true });
    await kv.getByRole("textbox", { name: "Key", exact: true }).fill("e2e-shared");
    await kv
      .getByRole("textbox", { name: "Value", exact: true })
      .fill("来自Administrator的公开Value");
    await kv.getByRole("button", { name: "Submit Put" }).click();
    await expect(kv.getByText("Put committed and applied")).toBeVisible();
    const history = viewer.getByRole("region", { name: "Recent administrator operations" });
    await expect(history).toContainText("来自Administrator的公开Value");
    await kv.getByRole("button", { name: "Submit Put" }).click();
    await expect(kv.getByRole("alert")).toContainText("Version conflict");
    await expect(history).toContainText("Version conflict");
    await kv.getByRole("button", { name: "Get consistent read" }).click();
    await kv.getByRole("button", { name: "Submit Get" }).click();
    await expect(kv.getByText("Get committed and applied")).toBeVisible();
    await expect(kv.getByRole("status").locator("code")).toHaveText("1");
    await admin.getByRole("button", { name: "Stop node 4", exact: true }).click();
    await expect(viewer.getByRole("article", { name: "Node 4", exact: true })).toContainText(
      "Stopped",
    );
    await admin.getByRole("button", { name: "Start node 4", exact: true }).click();
    await expect(viewer.getByRole("article", { name: "Node 4", exact: true })).not.toContainText(
      "Stopped",
    );

    // Chromium offline mode does not close an already-open SSE socket.
    // Reset retires that real stream; offline mode blocks its reconnect.
    await viewerContext.setOffline(true);
    await reset(admin);
    await expect(viewer.getByText("Disconnected · stale data", { exact: true })).toBeVisible();
    const staleId = await clusterId(viewer);
    await reset(admin);
    expect(await clusterId(viewer)).toBe(staleId);
    await expect(
      admin.getByRole("region", { name: "Recent administrator operations" }),
    ).toContainText("No completed");
    await viewerContext.setOffline(false);
    await live(viewer);
    await expect.poll(() => clusterId(viewer)).toBe(await clusterId(admin));
    await expect(history).toContainText("No completed");
    await expect(history).not.toContainText("e2e-shared");
    await expect(
      viewer.getByRole("button", { name: "Administrator sign in", exact: true }),
    ).toBeVisible();
    await admin.getByRole("button", { name: "Sign out", exact: true }).click();
    await expect(
      admin.getByRole("button", { name: "Administrator sign in", exact: true }),
    ).toBeVisible();
    expect((await admin.request.get(`${backendOrigin}/api/kv?key=e2e-shared`)).status()).toBe(401);
  } finally {
    await viewerContext.close();
  }
});

test("all four real scenarios converge and an anonymous viewer follows the run", async ({
  page: admin,
  browser,
  baseURL,
}) => {
  const viewerContext = await browser.newContext({ baseURL });
  try {
    const viewer = await viewerContext.newPage();
    await viewer.goto("/");
    await live(viewer);
    await login(admin);
    for (const [id, label] of [
      ["election-replication", "Election and replication"],
      ["leader-failover", "Leader failover"],
      ["network-partition", "Network partition"],
      ["snapshot-catchup", "Snapshot catch-up"],
    ]) {
      const old = await clusterId(admin);
      await admin.getByRole("button", { name: `Run ${label}`, exact: true }).click();
      await expect.poll(() => clusterId(admin)).not.toBe(old);
      await expect.poll(() => clusterId(viewer)).toBe(await clusterId(admin));
      await expect
        .poll(
          async () => {
            const current = (await state(admin)).scenario;
            return current.id === id ? current.status : "waiting";
          },
          { timeout: 90_000 },
        )
        .toBe("completed");
      for (const page of [admin, viewer]) {
        const panel = page.getByRole("region", { name: "Guided experiments", exact: true });
        await expect(
          panel.getByLabel("Experiment status"),
          `${id} ${page === admin ? "admin" : "viewer"}`,
        ).toHaveText("Completed", { timeout: 30_000 });
        await expect(panel.getByLabel("Experiment progress")).toHaveAttribute(
          "aria-valuenow",
          "100",
        );
      }
      const result = await state(admin);
      expect(result.nodes.every((n) => n.running && n.lastApplied === n.commitIndex)).toBe(true);
      expect(result.nodes.map((n) => n.id)).toEqual([0, 1, 2, 3, 4]);
      for (const node of result.nodes) expect(node.kv).toEqual(result.nodes[0].kv);
      if (id === "snapshot-catchup") {
        expect(result.nodes.some((n) => n.snapshotIndex > 0)).toBe(true);
        // Reconnecting replays the bounded history as individual native SSE
        // events. A full timeline must keep the page responsive during replay.
        await viewer.reload();
        await live(viewer);
        await expect(
          viewer
            .getByRole("region", { name: "Guided experiments", exact: true })
            .getByLabel("Experiment status"),
        ).toHaveText("Completed");
        await expect(
          viewer
            .getByRole("region", { name: "Event timeline" })
            .getByText("500 / 500 events", { exact: true }),
        ).toBeVisible();
        await expect(viewer.getByRole("region", { name: "Event timeline" })).toContainText(
          "installed the snapshot",
        );
      }
    }
    // Cancel after a real fault has been applied, then check restored controls.
    await admin.getByRole("button", { name: "Run Snapshot catch-up", exact: true }).click();
    await expect.poll(async () => (await state(admin)).nodes.some((n) => !n.running)).toBe(true);
    await expect(
      viewer.getByRole("button", { name: "Cancel and recover", exact: true }),
    ).toBeDisabled();
    await admin.getByRole("button", { name: "Cancel and recover", exact: true }).click();
    await expect.poll(async () => (await state(admin)).scenario.status).toBe("cancelled");
    await expect(admin.getByRole("button", { name: "Stop node 0", exact: true })).toBeEnabled();
    expect((await state(admin)).nodes.every((n) => n.running)).toBe(true);
  } finally {
    await viewerContext.close();
  }
});
