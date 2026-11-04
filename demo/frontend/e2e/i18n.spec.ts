import { expect, test, type Page } from "@playwright/test";

const labels = {
  en: {
    menu: "Choose language",
    option: "English",
    heading: "Make consensus visible.",
    aboutLink: "Architecture and boundaries",
    about: "Architecture and demo boundaries",
    open: "Open navigation",
    login: "Administrator sign in",
    password: "Administrator password",
  },
  "zh-CN": {
    menu: "选择语言",
    option: "简体中文",
    heading: "让共识看得见。",
    aboutLink: "架构与边界",
    about: "架构与演示边界",
    open: "打开导航",
    login: "管理员登录",
    password: "管理员密码",
  },
  ja: {
    menu: "言語を選択",
    option: "日本語",
    heading: "合意形成を、見える形に。",
    aboutLink: "構成と制約",
    about: "構成とデモの制約",
    open: "ナビゲーションを開く",
    login: "管理者ログイン",
    password: "管理者パスワード",
  },
} as const;
async function choose(page: Page, from: keyof typeof labels, to: keyof typeof labels) {
  await page.getByRole("button", { name: labels[from].menu, exact: true }).click();
  await page.getByRole("menuitemradio", { name: labels[to].option, exact: true }).click();
  await expect(page.locator("html")).toHaveAttribute("lang", to);
  await expect(page).toHaveTitle("RaftScope");
}
async function fits(page: Page, width: number) {
  await expect
    .poll(() => page.evaluate(() => document.documentElement.scrollWidth))
    .toBeLessThanOrEqual(width);
}

test("first visit is English regardless of browser language, and the selection survives navigation and reload", async ({
  browser,
  baseURL,
}) => {
  const context = await browser.newContext({ baseURL, locale: "ja-JP" });
  try {
    const page = await context.newPage();
    await page.goto("/");
    await expect(page).toHaveTitle("RaftScope");
    await expect(page.getByRole("heading", { name: labels.en.heading })).toBeVisible();
    await choose(page, "en", "ja");
    await expect(page).toHaveTitle("RaftScope");
    await expect(page.locator('meta[name="description"]')).toHaveAttribute(
      "content",
      /リアルタイム/,
    );
    await page.getByRole("link", { name: labels.ja.aboutLink, exact: true }).click();
    await page.reload();
    await expect(page).toHaveTitle("RaftScope");
    await expect(page.getByRole("heading", { name: labels.ja.about })).toBeVisible();
    expect(await page.evaluate(() => localStorage.getItem("raft-lab-language"))).toBe("ja");
    await choose(page, "ja", "zh-CN");
    await expect(page).toHaveTitle("RaftScope");
    await choose(page, "zh-CN", "en");
    await expect(page).toHaveTitle("RaftScope");
  } finally {
    await context.close();
  }
});

test("invalid preferences fall back to English and switching works when storage is blocked", async ({
  page,
}) => {
  await page.addInitScript(() => localStorage.setItem("raft-lab-language", "invalid"));
  await page.goto("/");
  await expect(page.getByRole("heading", { name: labels.en.heading })).toBeVisible();
  await page.addInitScript(() => {
    Storage.prototype.getItem = () => {
      throw Error("blocked");
    };
    Storage.prototype.setItem = () => {
      throw Error("blocked");
    };
  });
  await page.reload();
  const errors: string[] = [];
  page.on("pageerror", (error) => errors.push(error.message));
  await choose(page, "en", "zh-CN");
  await expect(page.getByRole("heading", { name: labels["zh-CN"].heading })).toBeVisible();
  await choose(page, "zh-CN", "ja");
  await expect(page.getByRole("heading", { name: labels.ja.heading })).toBeVisible();
  expect(errors).toEqual([]);
});

for (const width of [320, 768, 1440]) {
  for (const language of ["en", "zh-CN", "ja"] as const) {
    test(`${language} at ${width}px: navigation, panels and login fit`, async ({ page }) => {
      await page.setViewportSize({ width, height: 900 });
      await page.addInitScript(
        (language) => localStorage.setItem("raft-lab-language", language),
        language,
      );
      await page.goto("/");
      await expect(page).toHaveTitle("RaftScope");
      const text = labels[language];
      await expect(page.getByRole("heading", { name: text.heading })).toBeVisible();
      await expect(page.locator("html")).toHaveAttribute("lang", language);
      await fits(page, width);
      if (width < 768) {
        await page.getByRole("button", { name: text.open }).click();
        await expect(
          page.getByRole("dialog").getByRole("link", { name: "RaftScope", exact: true }),
        ).toBeVisible();
        await page
          .getByRole("dialog")
          .getByRole("link", { name: text.aboutLink, exact: true })
          .click();
      } else {
        await expect(page.getByRole("link", { name: "RaftScope", exact: true })).toBeVisible();
        await page.getByRole("link", { name: text.aboutLink, exact: true }).click();
      }
      await expect(page.getByRole("heading", { name: text.about })).toBeVisible();
      await expect(page).toHaveTitle("RaftScope");
      await fits(page, width);
      await page.getByRole("button", { name: text.login, exact: true }).click();
      const popup = page.getByRole("dialog", { name: text.login });
      await expect(popup).toBeVisible();
      await popup.getByLabel(text.password).fill("temporary-form-value");
      const box = (await popup.boundingBox())!;
      expect(box.x).toBeGreaterThanOrEqual(0);
      expect(box.x + box.width).toBeLessThanOrEqual(width);
      await page.keyboard.press("Escape");
      await expect(page.getByRole("button", { name: text.login, exact: true })).toBeFocused();
    });
  }
}

test("English administrator and Japanese visitor share one run with independently translated history", async ({
  page: admin,
  browser,
  baseURL,
}) => {
  const visitorContext = await browser.newContext({ baseURL });
  try {
    await visitorContext.addInitScript(() => localStorage.setItem("raft-lab-language", "ja"));
    const visitor = await visitorContext.newPage();
    await visitor.goto("/");
    await admin.goto("/");
    await admin.getByRole("button", { name: "Administrator sign in", exact: true }).click();
    await admin.getByLabel("Administrator password").fill(process.env.DEMO_E2E_PASSWORD!);
    await admin.getByRole("button", { name: "Sign in", exact: true }).click();
    await expect(admin.getByRole("button", { name: "Sign out", exact: true })).toBeVisible();
    await admin.getByRole("button", { name: "Run Election and replication", exact: true }).click();
    await expect(visitor.getByLabel("実験の状態", { exact: true })).toHaveText("完了");
    await expect(admin.getByLabel("Experiment status", { exact: true })).toHaveText("Completed");
    await expect(visitor.getByText("実験開始：選挙と複製", { exact: true })).toBeVisible();
    await expect(
      admin.getByText("Experiment started: Election and replication", { exact: true }),
    ).toBeVisible();
    await choose(visitor, "ja", "zh-CN");
    await expect(visitor.getByText("演示开始：选举与复制", { exact: true })).toBeVisible();
    await expect(admin.locator("html")).toHaveAttribute("lang", "en");
    await expect(admin.getByRole("button", { name: "Sign out", exact: true })).toBeVisible();
  } finally {
    await visitorContext.close();
  }
});
