import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { page, userEvent } from "vitest/browser";
import { useMutation } from "@tanstack/react-query";
import { request } from "@/api/http";
import { AppProviders } from "@/app/providers";
import { SessionMenu } from "./session-menu";
import { admin, guest, mockAPI, renderConsole } from "@/test/helpers";
import { render } from "vitest-browser-react";

beforeEach(() => {
  mockAPI();
});
afterEach(() => {
  vi.unstubAllGlobals();
});

test("guest shell, keyboard login, wrong password and logout", async () => {
  const { screen } = await renderConsole();
  await expect.element(screen.getByText("只读访客", { exact: true })).toBeVisible();
  await expect.element(screen.getByText("所有数据对访客可见。", { exact: false })).toBeVisible();
  await expect.element(screen.getByRole("button", { name: "提交 Put" })).toBeDisabled();
  await screen.getByRole("button", { name: "管理员登录" }).click();
  await screen.getByLabelText("管理员密码").fill("wrong");
  await userEvent.keyboard("{Enter}");
  await expect.element(screen.getByRole("alert")).toHaveTextContent("密码错误，请重试");
  await expect.element(screen.getByLabelText("管理员密码")).toHaveValue("");
  await screen.getByLabelText("管理员密码").fill("secret");
  await screen.getByRole("button", { name: "登录", exact: true }).click();
  await expect.element(screen.getByText("管理员", { exact: true })).toBeVisible();
  await expect.element(screen.getByRole("dialog")).not.toBeInTheDocument();
  await screen.getByRole("button", { name: "注销", exact: true }).click();
  await expect.element(screen.getByText("只读访客", { exact: true })).toBeVisible();
});

test("unconfigured administrator and narrow screen", async () => {
  mockAPI({ ...guest, adminConfigured: false });
  await page.viewport(390, 844);
  try {
    const { screen } = await renderConsole();
    await expect.element(screen.getByText("管理员未配置")).toBeVisible();
    await expect.element(screen.getByRole("button", { name: "管理员登录" })).toBeDisabled();
    expect(document.documentElement.scrollWidth).toBeLessThanOrEqual(390);
    await screen.getByRole("button", { name: "打开导航" }).click();
    await screen.getByRole("dialog").getByRole("link", { name: "架构与边界" }).click();
    await expect.element(screen.getByRole("heading", { name: "架构与演示边界" })).toBeVisible();
  } finally {
    await page.viewport(1280, 900);
  }
});

function ExpiryProbe() {
  const mutation = useMutation({ mutationFn: () => request("/kv?key=a") });
  return <button onClick={() => mutation.mutate()}>模拟过期请求</button>;
}
test("401 clears the administrator identity", async () => {
  const api = mockAPI(admin);
  const screen = await render(
    <AppProviders>
      <SessionMenu />
      <ExpiryProbe />
    </AppProviders>,
  );
  await expect.element(screen.getByText("管理员", { exact: true })).toBeVisible();
  api.setSession(guest);
  await screen.getByRole("button", { name: "模拟过期请求" }).click();
  await expect.element(screen.getByText("只读访客", { exact: true })).toBeVisible();
});
