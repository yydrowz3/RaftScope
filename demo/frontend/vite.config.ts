import tailwindcss from "@tailwindcss/vite";
import { defineConfig } from "vitest/config";
import react, { reactCompilerPreset } from "@vitejs/plugin-react";
import babel from "@rolldown/plugin-babel";
import { tanstackRouter } from "@tanstack/router-plugin/vite";
import { playwright } from "@vitest/browser-playwright";

import path from "path";
import type { Plugin } from "vite";
import { loadEnv } from "vite";
import { parseApiBaseURL } from "./src/api/base-url.ts";

const staticFrontend = process.env.DEMO_E2E_STATIC === "true";
const splitPreview: Plugin = {
  name: "split-static-preview",
  configurePreviewServer(server) {
    // Static hosting rewrites /about, while missing assets remain 404.
    server.middlewares.use((req, _res, next) => {
      if (req.url?.split("?")[0] === "/about") req.url = "/index.html";
      next();
    });
  },
};

// Validate before starting dev or producing assets, using Vite's dotenv precedence.
export default defineConfig(({ mode }) => {
  const env = loadEnv(mode, import.meta.dirname, "VITE_");
  parseApiBaseURL(env.VITE_API_BASE_URL);
  return {
    envDir: import.meta.dirname,
    appType: staticFrontend ? "mpa" : "spa",
    plugins: [
      ...(staticFrontend ? [splitPreview] : []),
      tanstackRouter({
        target: "react",
        autoCodeSplitting: true,
        quoteStyle: "double",
        semicolons: true,
      }),
      tailwindcss(),
      react(),
      babel({ presets: [reactCompilerPreset()] }),
    ],
    optimizeDeps: {
      include: [
        "react",
        "react-dom/client",
        "@base-ui/react/button",
        "@base-ui/react/dialog",
        "@base-ui/react/input",
        "@base-ui/react/menu",
        "@base-ui/react/merge-props",
        "@base-ui/react/progress",
        "@base-ui/react/separator",
        "@base-ui/react/toggle",
        "@base-ui/react/toggle-group",
        "@base-ui/react/use-render",
        "@tanstack/react-form",
        "@tanstack/react-query",
        "@tanstack/react-router",
        "class-variance-authority",
        "cn",
        "lucide-react",
        "zustand",
      ],
    },
    resolve: {
      dedupe: ["react", "react-dom"],
      alias: {
        "@": path.resolve(import.meta.dirname, "./src"),
      },
    },
    test: {
      include: ["src/**/*.test.{ts,tsx}"],
      browser: {
        enabled: true,
        provider: playwright(),
        instances: [{ browser: "chromium" }],
      },
    },
  };
});
