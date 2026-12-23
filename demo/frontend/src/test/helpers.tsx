import i18n from "@/i18n";
import { mockStream } from "./stream";
import "@/index.css";
import { vi } from "vitest";
import { createMemoryHistory, createRouter, RouterProvider } from "@tanstack/react-router";
import { render } from "vitest-browser-react";
import { routeTree } from "@/routeTree.gen";
import type { SessionResponse } from "@/types/api";

export const guest: SessionResponse = {
  authenticated: false,
  adminConfigured: true,
  expiresAt: null,
};
export const admin: SessionResponse = {
  authenticated: true,
  adminConfigured: true,
  expiresAt: "2026-11-04T20:00:00Z",
};
export function json(value: unknown, status = 200) {
  return new Response(JSON.stringify(value), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}
export function requestPath(input: RequestInfo | URL): string {
  const url = new URL(String(input), window.location.origin);
  return url.pathname + url.search;
}
export function mockAPI(initial = guest) {
  void i18n.changeLanguage("en");
  mockStream();
  let session = initial;
  const fetcher = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
    const path = requestPath(input);
    if (path === "/healthz") return json({ status: "ok" });
    if (path === "/api/auth/session") return json(session);
    if (path === "/api/auth/login") {
      if (JSON.parse(String(init?.body)).password !== "secret")
        return json({ code: "UNAUTHORIZED", message: "密码错误，请重试" }, 401);
      session = admin;
      return json(session);
    }
    if (path === "/api/auth/logout") {
      session = guest;
      return json(session);
    }
    return json({ code: "UNAUTHORIZED", message: "会话已失效，请重新登录" }, 401);
  });
  vi.stubGlobal("fetch", fetcher);
  return {
    fetcher,
    setSession: (value: SessionResponse) => {
      session = value;
    },
  };
}
export async function renderConsole(path = "/") {
  const router = createRouter({
    routeTree,
    history: createMemoryHistory({ initialEntries: [path] }),
  });
  await router.load();
  return { screen: await render(<RouterProvider router={router} />), router };
}
