import { MutationCache, QueryClient } from "@tanstack/react-query";
import { toast } from "@/components/ui/toast";
import { ApiError } from "./client";
import { reportConflict } from "./conflict";

declare module "@tanstack/react-query" {
  interface Register {
    mutationMeta: {
      /** Shown as a toast when the mutation succeeds. */
      success?: string;
      /** The mutation reports its own errors (a form does, inline). */
      silent?: boolean;
    };
  }
}

/**
 * The consoles' query client. A 4xx is an answer, not a blip: it is never
 * retried. Mutations toast their outcome unless they say otherwise; a version
 * conflict opens the conflict dialog instead.
 */
export function makeQueryClient(): QueryClient {
  return new QueryClient({
    defaultOptions: {
      queries: {
        staleTime: 15_000,
        refetchOnWindowFocus: true,
        retry: (count, err) =>
          !(err instanceof ApiError && err.status >= 400 && err.status < 500) && count < 2,
      },
      mutations: { retry: false },
    },
    mutationCache: new MutationCache({
      onSuccess: (_data, _vars, _ctx, mutation) => {
        if (mutation.meta?.success) toast.success(mutation.meta.success);
      },
      onError: (err, _vars, _ctx, mutation) => {
        // A version conflict asks whether to reload; an in-use refusal is
        // shown where the delete was confirmed.
        if (err instanceof ApiError && err.code === "version_conflict") {
          reportConflict();
          return;
        }
        if (mutation.meta?.silent || (err instanceof ApiError && err.code === "in_use")) return;
        toast.error(err instanceof Error ? err.message : "Something went wrong");
      },
    }),
  });
}
