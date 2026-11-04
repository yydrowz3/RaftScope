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
  await expect.element(screen.getByText("Read-only visitor", { exact: true })).toBeVisible();
  await expect
    .element(screen.getByText("All data is visible to visitors.", { exact: false }))
    .toBeVisible();
  await expect.element(screen.getByRole("button", { name: "Submit Put" })).toBeDisabled();
  await screen.getByRole("button", { name: "Administrator sign in" }).click();
  await screen.getByLabelText("Administrator password").fill("wrong");
  await userEvent.keyboard("{Enter}");
  await expect
    .element(screen.getByRole("alert"))
    .toHaveTextContent("Sign in as administrator and operate from the same-origin page.");
  await expect.element(screen.getByLabelText("Administrator password")).toHaveValue("");
  await screen.getByLabelText("Administrator password").fill("secret");
  await screen.getByRole("button", { name: "Sign in", exact: true }).click();
  await expect.element(screen.getByText("Administrator", { exact: true })).toBeVisible();
  await expect.element(screen.getByRole("dialog")).not.toBeInTheDocument();
  await screen.getByRole("button", { name: "Sign out", exact: true }).click();
  await expect.element(screen.getByText("Read-only visitor", { exact: true })).toBeVisible();
});

test("unconfigured administrator and narrow screen", async () => {
  mockAPI({ ...guest, adminConfigured: false });
  await page.viewport(390, 844);
  try {
    const { screen } = await renderConsole();
    await expect.element(screen.getByText("Administrator not configured")).toBeVisible();
    await expect
      .element(screen.getByRole("button", { name: "Administrator sign in" }))
      .toBeDisabled();
    expect(document.documentElement.scrollWidth).toBeLessThanOrEqual(390);
    await screen.getByRole("button", { name: "Open navigation" }).click();
    await screen
      .getByRole("dialog")
      .getByRole("link", { name: "Architecture and boundaries" })
      .click();
    await expect
      .element(screen.getByRole("heading", { name: "Architecture and demo boundaries" }))
      .toBeVisible();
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
  await expect.element(screen.getByText("Administrator", { exact: true })).toBeVisible();
  api.setSession(guest);
  await screen.getByRole("button", { name: "模拟过期请求" }).click();
  await expect.element(screen.getByText("Read-only visitor", { exact: true })).toBeVisible();
});
