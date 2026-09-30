import { QueryClientProvider } from "@tanstack/react-query";
import { render } from "@testing-library/react";
import type { ReactElement } from "react";
import { createMemoryRouter, RouterProvider, type RouteObject } from "react-router-dom";
import { makeQueryClient } from "@/api/query";
import { TooltipProvider } from "@/components/ui/tooltip";
import { Toaster } from "@/components/ui/toast";
import { WorkspaceProvider } from "@/features/org/workspace";
import { ThemeProvider } from "@/lib/theme";

/** Renders an element (or routes) with the consoles' providers, at a path. */
export function renderPage(ui: ReactElement | RouteObject[], path = "/") {
  const client = makeQueryClient();
  client.setDefaultOptions({ queries: { ...client.getDefaultOptions().queries, retry: false } });
  const routes: RouteObject[] = Array.isArray(ui) ? ui : [{ path: "*", element: ui }];
  const router = createMemoryRouter(routes, { initialEntries: [path] });
  const view = render(
    <ThemeProvider>
      <QueryClientProvider client={client}>
        <TooltipProvider>
          <WorkspaceProvider>
            <RouterProvider router={router} />
            <Toaster />
          </WorkspaceProvider>
        </TooltipProvider>
      </QueryClientProvider>
    </ThemeProvider>,
  );
  return { ...view, router, client };
}
