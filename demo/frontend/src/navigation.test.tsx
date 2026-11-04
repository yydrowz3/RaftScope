import { mockAPI } from "@/test/helpers";
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { render } from "vitest-browser-react";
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
  const router = createRouter({
    routeTree: testRouteTree,
    history: createMemoryHistory({ initialEntries: ["/"] }),
  });
  const screen = await render(<RouterProvider router={router} />);

  await expect.element(screen.getByRole("heading", { name: "让共识看得见。" })).toBeVisible();
  await screen.getByRole("link", { name: "架构与边界", exact: true }).click();
  await expect.element(screen.getByRole("heading", { name: "架构与演示边界" })).toBeVisible();
  expect(router.state.location.pathname).toBe("/about");

  await screen.getByRole("link", { name: "控制台", exact: true }).click();
  await expect.element(screen.getByRole("heading", { name: "让共识看得见。" })).toBeVisible();
  expect(router.state.location.pathname).toBe("/");

  router.history.push("/query-probe");
  await expect.element(screen.getByText("Query root layout is ready")).toBeVisible();
});
