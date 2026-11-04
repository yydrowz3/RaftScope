import { mockAPI } from "@/test/helpers";
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { render } from "vitest-browser-react";
import { page } from "vitest/browser";
import {
  createMemoryHistory,
  createRoute,
  createRouter,
  RouterProvider,
} from "@tanstack/react-router";
import { useQuery } from "@tanstack/react-query";
import { routeTree } from "@/routeTree.gen";
import { Route as IndexRoute } from "@/routes/index";
import { Route as AboutRoute } from "@/routes/about";

beforeEach(() => {
  mockAPI();
});
afterEach(() => {
  vi.unstubAllGlobals();
});

function QueryProbe() {
  const { data } = useQuery({
    queryKey: ["foundation-query-probe"],
    queryFn: async () => "Query root layout is ready",
  });
  return <p>{data ?? "Loading query"}</p>;
}

// Add a test-only descendant to exercise the actual root Query provider.
const queryRoute = createRoute({
  getParentRoute: () => routeTree,
  path: "/query-probe",
  component: QueryProbe,
});
const testRouteTree = routeTree.addChildren({ IndexRoute, AboutRoute, queryRoute });

test("navigates home and about under the Query root layout", async () => {
  await page.viewport(1280, 900);
  const router = createRouter({
    routeTree: testRouteTree,
    history: createMemoryHistory({ initialEntries: ["/"] }),
  });
  await router.load();
  const screen = await render(<RouterProvider router={router} />);

  await expect.element(screen.getByRole("link", { name: "RaftScope", exact: true })).toBeVisible();
  expect(document.title).toBe("RaftScope");
  await expect
    .element(screen.getByRole("heading", { name: "Make consensus visible." }))
    .toBeVisible();
  const activePanels = () =>
    document.querySelectorAll('nav[aria-label="Panel navigation"] a[data-status="active"]');
  expect(activePanels()).toHaveLength(0);
  await screen.getByRole("link", { name: "Cluster topology", exact: true }).click();
  expect(router.state.location.hash).toBe("cluster");
  expect(activePanels()).toHaveLength(1);
  expect(activePanels()[0].textContent?.trim()).toBe("Cluster topology");
  await screen.getByRole("link", { name: "Architecture and boundaries", exact: true }).click();
  await expect
    .element(screen.getByRole("heading", { name: "Architecture and demo boundaries" }))
    .toBeVisible();
  expect(router.state.location.pathname).toBe("/about");
  expect(document.title).toBe("RaftScope");

  await screen.getByRole("link", { name: "Console", exact: true }).click();
  await expect
    .element(screen.getByRole("heading", { name: "Make consensus visible." }))
    .toBeVisible();
  expect(router.state.location.pathname).toBe("/");

  router.history.push("/query-probe");
  await expect.element(screen.getByText("Query root layout is ready")).toBeVisible();
});
