import tailwindcss from "@tailwindcss/vite";
import { defineConfig } from "vitest/config";
import react, { reactCompilerPreset } from "@vitejs/plugin-react";
import babel from "@rolldown/plugin-babel";
import { tanstackRouter } from "@tanstack/router-plugin/vite";
import { playwright } from "@vitest/browser-playwright";

import path from "path";
import type { Plugin } from "vite";

const staticFrontend = process.env.DEMO_E2E_STATIC === "true";
const splitPreview: Plugin = {
  name: "split-static-preview",
  configurePreviewServer(server) {
    // Match the Render template: /about rewrites, missing assets remain 404.
    server.middlewares.use((req, _res, next) => {
      if (req.url?.split("?")[0] === "/about") req.url = "/index.html";
      next();
    });
  },
};

// https://vite.dev/config/
export default defineConfig({
  appType: staticFrontend ? "mpa" : "spa",
  // Preview is only a local static-site proxy for split-deployment E2E.
  preview: {
    proxy: {
      "/api": {
        target: process.env.DEMO_API_TARGET ?? "http://127.0.0.1:8080",
        changeOrigin: false,
      },
    },
  },
  server: {
    proxy: {
      "/api": {
        target: process.env.DEMO_API_TARGET ?? "http://127.0.0.1:8080",
        changeOrigin: false,
      },
    },
  },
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
      "@": path.resolve(__dirname, "./src"),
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
});
