// Fonts are served from our own origin: no third-party requests, and the
// page runs under a strict content security policy.
import "@fontsource/ibm-plex-sans/400.css";
import "@fontsource/ibm-plex-sans/500.css";
import "@fontsource/ibm-plex-sans/600.css";
import "@fontsource/ibm-plex-sans/700.css";
import "@fontsource/ibm-plex-mono/400.css";
import "@/styles/globals.css";
import { QueryClientProvider } from "@tanstack/react-query";
import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { createBrowserRouter, RouterProvider, type RouteObject } from "react-router-dom";
import { makeQueryClient } from "@/api/query";
import { ErrorBoundary } from "@/components/errors";
import { Toaster } from "@/components/ui/toast";
import { finishBoot } from "@/lib/boot";
import { cspNonce } from "@/lib/nonce";
import { watchSession } from "@/lib/session";
import { applyStoredTheme, ThemeProvider } from "@/lib/theme";

/** Starts one console: its routes, under the shared providers. */
export function boot(routes: RouteObject[]): void {
  applyStoredTheme();
  cspNonce();
  const queryClient = makeQueryClient();
  watchSession(queryClient);
  const router = createBrowserRouter(routes);
  createRoot(document.getElementById("root")!).render(
    <StrictMode>
      <ErrorBoundary>
        <ThemeProvider>
          <QueryClientProvider client={queryClient}>
            <RouterProvider router={router} />
            <Toaster />
          </QueryClientProvider>
        </ThemeProvider>
      </ErrorBoundary>
    </StrictMode>,
  );
  finishBoot();
}
