import { createContext, useContext, useEffect, useState } from "react";
import { healthURL } from "@/api/url";
import { acquireEvents } from "@/api/events";

type Phase = "checking" | "waking" | "timeout" | "ready";
export const Startup = createContext<{ phase: Phase; retry: () => void }>({
  phase: "checking",
  retry: () => {},
});

export function useStartup() {
  return useContext(Startup);
}

export function useServerStartup() {
  const [attempt, setAttempt] = useState(0);
  const [phase, setPhase] = useState<Phase>("checking");

  useEffect(() => {
    let stopped = false;
    let probe: AbortController;
    let delay = 2000;
    let next: number | undefined;
    const notice = window.setTimeout(() => setPhase("waking"), 3000);
    const deadline = window.setTimeout(() => {
      stop();
      setPhase("timeout");
    }, 120_000);

    async function check() {
      probe = new AbortController();
      const timeout = window.setTimeout(() => probe.abort(), 10_000);
      try {
        // A platform loading page can return HTTP 200 before the API is ready.
        const response = await fetch(healthURL, {
          cache: "no-store",
          credentials: "omit",
          signal: probe.signal,
        });
        if (response.ok && (await response.json())?.status === "ok" && !probe.signal.aborted) {
          window.clearTimeout(notice);
          window.clearTimeout(deadline);
          setPhase("ready");
          return;
        }
      } catch {
        // Only the read-only health probe is retried, never an administrator action.
      } finally {
        window.clearTimeout(timeout);
      }
      if (stopped) return;
      next = window.setTimeout(check, delay);
      delay = Math.min(delay * 2, 10_000);
    }
    function stop() {
      stopped = true;
      probe.abort();
      window.clearTimeout(notice);
      window.clearTimeout(deadline);
      window.clearTimeout(next);
    }
    void check();
    return stop;
  }, [attempt]);

  useEffect(() => {
    // The stream delivers the initial cluster snapshot before any live updates.
    if (phase === "ready") return acquireEvents();
  }, [phase]);

  function retry() {
    setPhase("checking");
    setAttempt((value) => value + 1);
  }
  return { phase, retry };
}
