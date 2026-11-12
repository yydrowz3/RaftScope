import { fileURLToPath } from "node:url";
import { defineConfig } from "@playwright/test";
import config from "./playwright.config.ts";

const origin = "http://localhost:18080";

export default defineConfig({
  ...config,
  testDir: "./e2e-same-origin",
  use: { ...config.use, baseURL: origin },
  webServer: {
    command:
      "pnpm build && cd ../backend && go build -o ../frontend/node_modules/.cache/e2e-backend ./cmd/demo && exec ../frontend/node_modules/.cache/e2e-backend",
    cwd: fileURLToPath(new URL(".", import.meta.url)),
    url: `${origin}/healthz`,
    env: {
      // Override dotenv files too: this build must use relative API paths.
      VITE_API_BASE_URL: "",
      PORT: "18080",
      ADMIN_PASSWORD: process.env.DEMO_E2E_PASSWORD!,
      ALLOW_INSECURE_HTTP: "true",
      SESSION_SAME_SITE: "strict",
      PUBLIC_ORIGIN: origin,
      TRUSTED_PROXY_CIDRS: "",
      STATIC_DIR: fileURLToPath(new URL("./dist", import.meta.url)),
    },
    reuseExistingServer: false,
    gracefulShutdown: { signal: "SIGTERM", timeout: 10_000 },
    stdout: "ignore",
    stderr: "pipe",
  },
});
