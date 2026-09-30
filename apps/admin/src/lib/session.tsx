import { useMutation, useQuery, useQueryClient, type QueryClient } from "@tanstack/react-query";
import { useCallback, type ReactNode } from "react";
import { Navigate, useLocation } from "react-router-dom";
import { ApiError, client, onUnauthorized, unwrap, type Schemas } from "@/api/client";
import { Forbidden } from "@/components/errors";
import { NexiqMark } from "@/components/nexiq-mark";

export type Me = Schemas["Me"];

export const meKey = ["me"] as const;

// The session is an HttpOnly cookie the page can't read, so whether the page
// is signed in is whatever GET /v1/me says: an account, or null.
async function fetchMe(): Promise<Me | null> {
  try {
    return await unwrap(client.GET("/v1/me"));
  } catch (err) {
    if (err instanceof ApiError && (err.status === 401 || err.status === 403)) return null;
    throw err;
  }
}

export function useMe() {
  return useQuery({ queryKey: meKey, queryFn: fetchMe, staleTime: 60_000 });
}

/** Forgets the session when any call finds it gone (expired, revoked). */
export function watchSession(qc: QueryClient): void {
  onUnauthorized(() => qc.setQueryData(meKey, null));
}

export function useSignOut() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: () => unwrap(client.POST("/v1/auth/logout")),
    meta: { silent: true },
    onSettled: () => {
      qc.clear();
      qc.setQueryData(meKey, null);
    },
  });
}

/** Loads the account again, e.g. after signing in. */
export function useRefreshMe() {
  const qc = useQueryClient();
  return useCallback(
    () => qc.fetchQuery({ queryKey: meKey, queryFn: fetchMe, staleTime: 0 }),
    [qc],
  );
}

/**
 * While the session loads: the NEXIQ badge over an indeterminate bar (the
 * wait reports no progress, so the bar sweeps rather than fills). It matches
 * the HTML boot splash exactly, which covers it on a page load
 * (src/boot-splash.ts); data-boot keeps that splash up until a real page.
 */
export function BootScreen() {
  return (
    <div
      className="flex min-h-svh items-center justify-center"
      role="progressbar"
      aria-busy="true"
      aria-label="Loading NEXIQ"
      data-boot
    >
      <div className="flex flex-col items-center gap-6">
        <NexiqMark className="size-16 text-foreground" />
        <div className="h-1 w-40 overflow-hidden rounded-full bg-muted">
          <div className="h-full w-2/5 animate-indeterminate rounded-full bg-primary motion-reduce:w-full motion-reduce:animate-pulse" />
        </div>
      </div>
    </div>
  );
}

/** Shows children to an account signed in with the given scope. */
export function RequireSession({ scope, children }: { scope: Me["scope"]; children: ReactNode }) {
  const { data: me, isPending } = useMe();
  const location = useLocation();
  if (isPending) return <BootScreen />;
  if (!me) {
    return <Navigate to="/login" replace state={{ from: location.pathname + location.search }} />;
  }
  // Signed in, but for another console: sending it to /login would bounce
  // straight back here.
  if (me.scope !== scope) {
    return (
      <Forbidden message="This sign-in is for another NEXIQ console. Sign out, then sign in here." />
    );
  }
  return <>{children}</>;
}
