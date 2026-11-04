import { test, expect, type Page } from "@playwright/test";

async function chooseTheme(page: Page, name: string) {
  await page.getByRole("button", { name: "Choose theme" }).click();
  await page.getByRole("menuitemradio", { name, exact: true }).click();
}
async function isDark(page: Page, dark: boolean) {
  await expect
    .poll(() => page.locator("html").evaluate((element) => element.classList.contains("dark")))
    .toBe(dark);
  await expect(page.locator("html")).toHaveCSS("color-scheme", dark ? "dark" : "light");
}

async function brandIsVisible(page: Page, dark: boolean) {
  const brand = page
    .getByRole("link", { name: "RaftScope", exact: true })
    .filter({ visible: true });
  await expect(brand).toBeVisible();
  const logo = brand.locator("img");
  await expect(logo).toBeVisible();
  await expect
    .poll(() => logo.evaluate((image: HTMLImageElement) => image.naturalWidth))
    .toBeGreaterThan(0);
  await expect(logo).toHaveCSS("filter", dark ? "invert(1)" : "none");
}

test("follows the system, persists overrides and themes portal dialogs", async ({ page }) => {
  await page.emulateMedia({ colorScheme: "dark" });
  await page.goto("/");
  await isDark(page, true);
  await brandIsVisible(page, true);
  await chooseTheme(page, "Light");
  await isDark(page, false);
  await brandIsVisible(page, false);
  await page.reload();
  await isDark(page, false);
  await expect
    .poll(() => page.evaluate(() => localStorage.getItem("raft-lab-theme")))
    .toBe("light");
  await page.emulateMedia({ colorScheme: "light" });
  await page.emulateMedia({ colorScheme: "dark" });
  await isDark(page, false);
  await page.getByRole("button", { name: "Administrator sign in", exact: true }).click();
  const popup = page.getByRole("dialog", { name: "Administrator sign in" });
  await expect(popup).toBeVisible();
  const lightBackground = await popup.evaluate(
    (element) => getComputedStyle(element).backgroundColor,
  );
  await page.getByRole("button", { name: "Close sign in" }).click();
  await chooseTheme(page, "System");
  await isDark(page, true);
  await page.getByRole("button", { name: "Administrator sign in", exact: true }).click();
  await expect(popup).toBeVisible();
  expect(await popup.evaluate((element) => getComputedStyle(element).backgroundColor)).not.toBe(
    lightBackground,
  );
  await page.getByRole("button", { name: "Close sign in" }).click();
  await page.emulateMedia({ colorScheme: "light" });
  await isDark(page, false);
  await page.reload();
  await isDark(page, false);
  await page.emulateMedia({ colorScheme: "dark" });
  await isDark(page, true);
});

test("applies a saved theme before the application module executes", async ({ page }) => {
  await page.emulateMedia({ colorScheme: "light" });
  await page.addInitScript(() => localStorage.setItem("raft-lab-theme", "dark"));
  await page.route("**/*", (route) =>
    route.request().resourceType() === "script" ? route.abort() : route.continue(),
  );
  await page.goto("/", { waitUntil: "domcontentloaded" });
  await expect(page).toHaveTitle("RaftScope");
  await isDark(page, true);
  await expect(page.locator("#root")).toBeEmpty();
});

test("theme selection works when browser storage is unavailable", async ({ page }) => {
  await page.addInitScript(() => {
    Storage.prototype.getItem = () => {
      throw new Error("Storage blocked");
    };
    Storage.prototype.setItem = () => {
      throw new Error("Storage blocked");
    };
  });
  await page.emulateMedia({ colorScheme: "light" });
  const errors: string[] = [];
  page.on("pageerror", (error) => errors.push(error.message));
  await page.goto("/");
  await isDark(page, false);
  await chooseTheme(page, "Dark");
  await isDark(page, true);
  await chooseTheme(page, "Light");
  await isDark(page, false);
  expect(errors).toEqual([]);
});

for (const width of [320, 768, 1440]) {
  for (const theme of ["light", "dark"] as const) {
    test(`${width}px ${theme}: responsive navigation, tables and focus`, async ({ page }) => {
      await page.setViewportSize({ width, height: 900 });
      await page.emulateMedia({ colorScheme: theme, reducedMotion: "reduce" });
      await page.goto("/");
      await expect(page.getByText("Live connection", { exact: true })).toBeVisible();
      await isDark(page, theme === "dark");
      await expect
        .poll(() => page.evaluate(() => document.documentElement.scrollWidth))
        .toBeLessThanOrEqual(width);
      const layout = page.getByRole("region", { name: "Cluster topology", exact: true });
      await expect(layout.getByRole("article")).toHaveCount(5);
      await expect(layout.getByLabel("Link controls").getByRole("button")).toHaveCount(10);
      const topology = layout.locator('svg[aria-labelledby="topology-title"]');
      await expect(topology.locator("circle")).toHaveCount(5);
      await expect(topology.locator("line")).toHaveCount(10);
      expect(
        await topology.evaluate((svg) => {
          const box = svg.getBoundingClientRect();
          return Array.from(svg.querySelectorAll("circle, text")).every((element) => {
            const item = element.getBoundingClientRect();
            return (
              item.left >= box.left &&
              item.right <= box.right &&
              item.top >= box.top &&
              item.bottom <= box.bottom
            );
          });
        }),
      ).toBe(true);
      const kv = page.getByRole("region", { name: "KV workbench", exact: true });
      const clusterBox = (await layout.boundingBox())!;
      const kvBox = (await kv.boundingBox())!;
      if (width >= 1280) expect(Math.abs(clusterBox.y - kvBox.y)).toBeLessThan(2);
      else expect(kvBox.y).toBeGreaterThan(clusterBox.y);
      await page.screenshot({ path: `/tmp/raft-lab-${width}-${theme}.png`, fullPage: true });
      await page.getByRole("button", { name: "Choose theme" }).focus();
      await page.keyboard.press("Tab");
      const focusedButton = page.getByRole("button", {
        name: "Administrator sign in",
        exact: true,
      });
      await expect(focusedButton).toBeFocused();
      const focus = await focusedButton.evaluate((element) => {
        const style = getComputedStyle(element);
        return (
          style.boxShadow !== "none" ||
          (style.outlineStyle !== "none" && parseFloat(style.outlineWidth) > 0)
        );
      });
      expect(focus).toBe(true);
      if (width < 768) {
        const trigger = page.getByRole("button", { name: "Open navigation" });
        await trigger.click();
        await expect(page.getByRole("dialog", { name: "Workspace navigation" })).toBeVisible();
        await brandIsVisible(page, theme === "dark");
        await page.screenshot({ path: `/tmp/raftscope-navigation-${width}-${theme}.png` });
        await page.keyboard.press("Escape");
        await expect(trigger).toBeFocused();
        await trigger.click();
        await page
          .getByRole("dialog")
          .getByRole("link", { name: "Architecture and boundaries", exact: true })
          .click();
        await expect(page.getByRole("dialog")).toHaveCount(0);
      } else {
        await expect(page.getByRole("button", { name: "Open navigation" })).toBeHidden();
        await brandIsVisible(page, theme === "dark");
        await page.getByRole("link", { name: "Architecture and boundaries", exact: true }).click();
      }
      await expect(
        page.getByRole("heading", { name: "Architecture and demo boundaries" }),
      ).toBeVisible();
      await expect
        .poll(() => page.evaluate(() => document.documentElement.scrollWidth))
        .toBeLessThanOrEqual(width);
      await page.getByRole("button", { name: "Administrator sign in", exact: true }).click();
      const dialog = page.getByRole("dialog", { name: "Administrator sign in" });
      await expect(dialog).toBeVisible();
      const box = (await dialog.boundingBox())!;
      expect(box.x).toBeGreaterThanOrEqual(0);
      expect(box.x + box.width).toBeLessThanOrEqual(width);
      await page.getByLabel("Administrator password").fill("temporary-form-value");
      await page.keyboard.press("Escape");
      await expect(
        page.getByRole("button", { name: "Administrator sign in", exact: true }),
      ).toBeFocused();
      if (width === 1440) {
        const favicon = await page.locator('link[rel="icon"]').getAttribute("href");
        expect(favicon).toBe("/favicon.svg?v=raftscope-1");
        const response = await page.goto(favicon!);
        expect(response?.status()).toBe(200);
        expect(response?.headers()["content-type"]).toContain("image/svg+xml");
        await expect(page.locator("svg > image")).toHaveCSS(
          "filter",
          theme === "dark" ? "invert(1)" : "none",
        );
        await page.screenshot({ path: `/tmp/raftscope-favicon-${theme}.png` });
      }
    });
  }
}
