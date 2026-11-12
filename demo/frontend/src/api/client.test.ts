import { afterEach, expect, test, vi } from "vitest";
import { parseApiBaseURL } from "./base-url";
import { request } from "./http";
import { acquireEvents } from "./events";
import { mockStream, stream } from "@/test/stream";

afterEach(() => vi.unstubAllGlobals());

test.each([undefined, "", " ", "\t\n"])(
  "defaults empty backend origin %s to same-origin requests",
  (value) => expect(parseApiBaseURL(value)).toBe(""),
);

test.each([
  "/api",
  "localhost:8080",
  "ftp://api.test",
  "https://api.test/api",
  "https://user:pass@api.test",
  "https://api.test?x=1",
  "https://api.test#hash",
  "https://api.test?",
  "https://api.test#",
  "https://api.test\\path",
])("rejects invalid backend origin %s", (value) =>
  expect(() => parseApiBaseURL(value)).toThrow("VITE_API_BASE_URL"),
);

test("normalizes backend origins and trailing slashes", () => {
  expect(parseApiBaseURL(" http://localhost:8080/// ")).toBe("http://localhost:8080");
  expect(parseApiBaseURL("https://API.example.com/")).toBe("https://api.example.com");
});

test("HTTP and SSE use the configured base or same-origin paths with credentials", async () => {
  const base = parseApiBaseURL(import.meta.env.VITE_API_BASE_URL);
  const fetcher = vi.fn().mockResolvedValue(new Response('{"ok":true}'));
  vi.stubGlobal("fetch", fetcher);
  await expect(
    request("/kv?key=a%20b%26c", { signal: new AbortController().signal }),
  ).resolves.toEqual({ ok: true });
  expect(fetcher).toHaveBeenCalledWith(
    `${base}/api/kv?key=a%20b%26c`,
    expect.objectContaining({ credentials: "include" }),
  );
  mockStream();
  const release = acquireEvents();
  try {
    expect(stream().url).toBe(`${base}/api/events`);
    expect(stream().withCredentials).toBe(true);
  } finally {
    release();
  }
});
