import { test, expect } from "@playwright/test";

test("combined deployment uses same-origin HTTP, SSE and administrator sessions", async ({
  page,
  baseURL,
}) => {
  const requests: string[] = [];
  page.on("request", (request) => {
    if (new URL(request.url()).pathname.startsWith("/api/")) requests.push(request.url());
  });
  await page.goto("/");
  await expect(page.getByText("Live connection", { exact: true })).toBeVisible();
  await expect.poll(() => requests.includes(`${baseURL}/api/auth/session`)).toBe(true);
  expect(requests).toContain(`${baseURL}/api/events`);
  expect((await page.request.get("/api/kv?key=same-origin")).status()).toBe(401);

  await page.getByRole("button", { name: "Administrator sign in", exact: true }).click();
  // Keep the temporary password out of fill() diagnostics and artifacts.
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
  await page.reload();
  await expect(page.getByText("Live connection", { exact: true })).toBeVisible();
  await expect(page.getByRole("button", { name: "Sign out", exact: true })).toBeVisible();

  const kv = page.getByRole("region", { name: "KV workbench", exact: true });
  await kv.getByRole("textbox", { name: "Key", exact: true }).fill("same-origin");
  await kv.getByRole("textbox", { name: "Value", exact: true }).fill("combined deployment");
  await kv.getByRole("button", { name: "Submit Put" }).click();
  await expect(kv.getByText("Put committed and applied")).toBeVisible();
  await kv.getByRole("button", { name: "Get consistent read" }).click();
  await kv.getByRole("button", { name: "Submit Get" }).click();
  await expect(kv.getByText("Get committed and applied")).toBeVisible();
  await expect(kv.getByRole("status")).toContainText("combined deployment");
  expect(requests.some((url) => new URL(url).pathname === "/api/kv")).toBe(true);

  expect((await page.request.get("/assets/missing.js")).status()).toBe(404);
  expect((await page.request.get("/api/missing")).status()).toBe(404);
  await page.goto("/about");
  await expect(page.getByRole("main")).toBeVisible();
  await page.getByRole("button", { name: "Sign out", exact: true }).click();
  await expect(
    page.getByRole("button", { name: "Administrator sign in", exact: true }),
  ).toBeVisible();
  expect(requests.every((url) => new URL(url).origin === baseURL)).toBe(true);
});
