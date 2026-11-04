import { test, expect, type Page } from "@playwright/test";

async function chooseTheme(page: Page, name: string) {
  await page.getByRole("button", { name: "选择主题" }).click();
  await page.getByRole("menuitemradio", { name, exact: true }).click();
}
async function isDark(page: Page, dark: boolean) {
  await expect
    .poll(() => page.locator("html").evaluate((element) => element.classList.contains("dark")))
    .toBe(dark);
  await expect(page.locator("html")).toHaveCSS("color-scheme", dark ? "dark" : "light");
}

test("follows the system, persists overrides and themes portal dialogs", async ({ page }) => {
  await page.emulateMedia({ colorScheme: "dark" });
  await page.goto("/");
  await isDark(page, true);
  await chooseTheme(page, "浅色");
  await isDark(page, false);
  await page.reload();
  await isDark(page, false);
  await expect
    .poll(() => page.evaluate(() => localStorage.getItem("raft-lab-theme")))
    .toBe("light");
  await page.emulateMedia({ colorScheme: "light" });
  await page.emulateMedia({ colorScheme: "dark" });
  await isDark(page, false);
  await page.getByRole("button", { name: "管理员登录", exact: true }).click();
  const popup = page.getByRole("dialog", { name: "管理员登录" });
  await expect(popup).toBeVisible();
  const lightBackground = await popup.evaluate(
    (element) => getComputedStyle(element).backgroundColor,
  );
  await page.getByRole("button", { name: "关闭登录" }).click();
  await chooseTheme(page, "跟随系统");
  await isDark(page, true);
  await page.getByRole("button", { name: "管理员登录", exact: true }).click();
  await expect(popup).toBeVisible();
  expect(await popup.evaluate((element) => getComputedStyle(element).backgroundColor)).not.toBe(
    lightBackground,
  );
  await page.getByRole("button", { name: "关闭登录" }).click();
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
  await chooseTheme(page, "深色");
  await isDark(page, true);
  await chooseTheme(page, "浅色");
  await isDark(page, false);
  expect(errors).toEqual([]);
});

for (const width of [320, 768, 1440]) {
  for (const theme of ["light", "dark"] as const) {
    test(`${width}px ${theme}: responsive navigation, tables and focus`, async ({ page }) => {
      await page.setViewportSize({ width, height: 900 });
      await page.emulateMedia({ colorScheme: theme, reducedMotion: "reduce" });
      await page.goto("/");
      await expect(page.getByText("实时连接", { exact: true })).toBeVisible();
      await isDark(page, theme === "dark");
      await expect
        .poll(() => page.evaluate(() => document.documentElement.scrollWidth))
        .toBeLessThanOrEqual(width);
      const layout = page.getByRole("region", { name: "集群拓扑", exact: true });
      await expect(layout.getByRole("article")).toHaveCount(5);
      await expect(layout.getByLabel("链路控制").getByRole("button")).toHaveCount(10);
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
      const kv = page.getByRole("region", { name: "KV 操作台", exact: true });
      const clusterBox = (await layout.boundingBox())!;
      const kvBox = (await kv.boundingBox())!;
      if (width >= 1280) expect(Math.abs(clusterBox.y - kvBox.y)).toBeLessThan(2);
      else expect(kvBox.y).toBeGreaterThan(clusterBox.y);
      await page.screenshot({ path: `/tmp/raft-lab-${width}-${theme}.png`, fullPage: true });
      await page.getByRole("button", { name: "选择主题" }).focus();
      await page.keyboard.press("Tab");
      const focus = await page.locator(":focus").evaluate((element) => {
        const style = getComputedStyle(element);
        return (
          style.boxShadow !== "none" ||
          (style.outlineStyle !== "none" && parseFloat(style.outlineWidth) > 0)
        );
      });
      expect(focus).toBe(true);
      if (width < 768) {
        const trigger = page.getByRole("button", { name: "打开导航" });
        await trigger.click();
        await expect(page.getByRole("dialog", { name: "工作空间导航" })).toBeVisible();
        await page.keyboard.press("Escape");
        await expect(trigger).toBeFocused();
        await trigger.click();
        await page
          .getByRole("dialog")
          .getByRole("link", { name: "架构与边界", exact: true })
          .click();
        await expect(page.getByRole("dialog")).toHaveCount(0);
      } else {
        await expect(page.getByRole("button", { name: "打开导航" })).toBeHidden();
        await page.getByRole("link", { name: "架构与边界", exact: true }).click();
      }
      await expect(page.getByRole("heading", { name: "架构与演示边界" })).toBeVisible();
      await expect
        .poll(() => page.evaluate(() => document.documentElement.scrollWidth))
        .toBeLessThanOrEqual(width);
      await page.getByRole("button", { name: "管理员登录", exact: true }).click();
      const dialog = page.getByRole("dialog", { name: "管理员登录" });
      await expect(dialog).toBeVisible();
      const box = (await dialog.boundingBox())!;
      expect(box.x).toBeGreaterThanOrEqual(0);
      expect(box.x + box.width).toBeLessThanOrEqual(width);
      await page.getByLabel("管理员密码").fill("temporary-form-value");
      await page.keyboard.press("Escape");
      await expect(page.getByRole("button", { name: "管理员登录", exact: true })).toBeFocused();
    });
  }
}
