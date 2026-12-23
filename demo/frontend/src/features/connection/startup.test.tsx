import { act } from "react";
import { afterEach, expect, test, vi } from "vitest";
import { render } from "vitest-browser-react";
import { AppProviders } from "@/app/providers";
import { useAccess } from "@/features/auth/access";
import { admin, json, mockAPI, requestPath } from "@/test/helpers";
import { clusterState } from "@/test/fixtures";
import { MockEventSource, stream } from "@/test/stream";
import { StartupNotice } from "./status";

function Controls() {
  const { canOperate } = useAccess();
  return <button disabled={!canOperate}>Write</button>;
}

async function mount() {
  vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout"] });
  return render(
    <AppProviders>
      <StartupNotice />
      <Controls />
    </AppProviders>,
  );
}

async function advance(ms: number) {
  await act(async () => {
    await vi.advanceTimersByTimeAsync(ms);
  });
}

afterEach(() => {
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

test("waits for JSON health, then starts a single stream and enables writes only on live state", async () => {
  const { fetcher } = mockAPI(admin);
  // Keep body decoding on the fake clock instead of the browser's stream task queue.
  const loading = new Response("<html>Starting</html>");
  vi.spyOn(loading, "json").mockRejectedValue(new SyntaxError("HTML"));
  const pending = json({ status: "starting" });
  vi.spyOn(pending, "json").mockResolvedValue({ status: "starting" });
  fetcher
    .mockResolvedValueOnce(loading)
    .mockRejectedValueOnce(new TypeError("offline"))
    .mockResolvedValueOnce(json({ status: "ok" }, 503))
    .mockResolvedValueOnce(pending);
  const screen = await mount();
  const write = screen.getByText("Write").element() as HTMLButtonElement;
  await advance(0);
  await advance(2999);
  expect(document.body.textContent).not.toContain("Waking up");
  await advance(1);
  expect(document.body.textContent).toContain("Waking up");
  await advance(20_999);
  expect(fetcher.mock.calls.map(([url]) => requestPath(url))).toEqual(Array(4).fill("/healthz"));
  expect(MockEventSource.instances).toHaveLength(0);
  expect(write.disabled).toBe(true);
  await advance(1);
  await advance(0);
  await advance(10);
  expect(fetcher.mock.calls.map(([url]) => requestPath(url)).slice(4)).toEqual([
    "/healthz",
    "/api/auth/session",
  ]);
  expect(document.body.textContent).not.toContain("Waking up");
  expect(MockEventSource.instances).toHaveLength(1);
  expect(write.disabled).toBe(true);
  await act(() => stream().send("state", clusterState()));
  expect(write.disabled).toBe(false);
  await advance(120_000);
  expect(fetcher).toHaveBeenCalledTimes(6);
});

test("stops at two minutes and a manual retry starts a fresh attempt", async () => {
  const { fetcher } = mockAPI();
  const original = fetcher.getMockImplementation()!;
  fetcher.mockImplementation(async () => json({}, 503));
  const screen = await mount();
  await advance(119_999);
  expect(document.body.textContent).toContain("Waking up");
  await advance(1);
  const retry = screen.getByText("Retry").element() as HTMLButtonElement;
  const count = fetcher.mock.calls.length;
  await advance(30_000);
  expect(fetcher).toHaveBeenCalledTimes(count);
  expect(MockEventSource.instances).toHaveLength(0);
  fetcher.mockImplementation(original);
  await act(() => retry.click());
  await advance(10);
  expect(MockEventSource.instances).toHaveLength(1);
  expect(document.body.textContent).not.toContain("Retry");
});

test("aborts a stalled probe and cancels further checks on unmount", async () => {
  const { fetcher } = mockAPI();
  fetcher.mockImplementation(
    (_, init) =>
      new Promise<Response>((_, reject) => {
        init?.signal?.addEventListener("abort", () => reject(new Error("aborted")));
      }),
  );
  const screen = await mount();
  await advance(12_000);
  expect(fetcher).toHaveBeenCalledTimes(2);
  expect(fetcher.mock.calls[0][1]?.signal?.aborted).toBe(true);
  await screen.unmount();
  expect(fetcher.mock.calls[1][1]?.signal?.aborted).toBe(true);
  await advance(120_000);
  expect(fetcher).toHaveBeenCalledTimes(2);
});
