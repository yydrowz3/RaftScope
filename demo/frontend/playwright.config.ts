import { randomBytes } from "node:crypto";
import { fileURLToPath } from "node:url";
import { defineConfig } from "@playwright/test";

// Inherit into workers and the server, without writing credentials to disk.
process.env.DEMO_E2E_PASSWORD ??= randomBytes(24).toString("hex");
const staticFrontend = process.env.DEMO_E2E_STATIC === "true";
const frontendHost = "localhost";
const origin = `http://${frontendHost}:4173`;

export default defineConfig({
  testDir: "./e2e",
  testMatch: "**/*.spec.ts",
  fullyParallel: false,
  workers: 1, // Every browser observes the same shared cluster.
  retries: 0,
  timeout: 120_000,
  expect: { timeout: 10_000 },
  reporter: "list",
  use: {
    baseURL: origin,
    browserName: "chromium",
    trace: "off",
    screenshot: "off",
    video: "off",
  },
  webServer: [
    {
      command:
        "go build -o ../frontend/node_modules/.cache/e2e-backend ./cmd/demo && exec ../frontend/node_modules/.cache/e2e-backend",
      cwd: fileURLToPath(new URL("../backend", import.meta.url)),
      url: "http://localhost:18080/healthz",
      env: {
        PORT: "18080",
        ADMIN_PASSWORD: process.env.DEMO_E2E_PASSWORD,
        ALLOW_INSECURE_HTTP: "true",
        SESSION_SAME_SITE: "strict",
        PUBLIC_ORIGIN: origin,
        TRUSTED_PROXY_CIDRS: "",
        STATIC_DIR: "", // API process serves no frontend in either mode.
      },
      reuseExistingServer: false,
      gracefulShutdown: { signal: "SIGTERM", timeout: 10_000 },
      stdout: "ignore",
      stderr: "pipe",
    },
    {
      command: staticFrontend
        ? "pnpm build && pnpm preview --host localhost --port 4173 --strictPort"
        : "pnpm dev --host localhost --port 4173 --strictPort",
      url: origin,
      env: { VITE_API_BASE_URL: "http://localhost:18080" },
      reuseExistingServer: false,
      gracefulShutdown: { signal: "SIGTERM", timeout: 10_000 },
    },
  ],
});
