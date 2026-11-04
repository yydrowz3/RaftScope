import { createRootRoute } from "@tanstack/react-router";
import { AppProviders } from "@/app/providers";
import { Shell } from "@/app/shell";

export const Route = createRootRoute({
  component: () => (
    <AppProviders>
      <Shell />
    </AppProviders>
  ),
});
