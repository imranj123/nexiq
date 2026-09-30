// The consoles' client for the NEXIQ cloud API. Types come from the committed
// contract (protocol/cloud-openapi.yaml) through schema.gen.ts — regenerate
// with `npm run gen:api` — so a server change that breaks a console fails to
// compile instead of failing in production.
import createClient from "openapi-fetch";
import type { components, paths } from "./schema.gen";

export type Schemas = components["schemas"];
export type { paths };

// The API is served from the same origin as the page (in development Vite
// proxies /v1 to the cloud and keeps the Host). The session is a host-only
// cookie the page never sees. Tests point VITE_API_URL at a fake.
const API_URL = import.meta.env.VITE_API_URL ?? "";

/** A failed API call: the problem document's detail, with its stable code. */
export class ApiError extends Error {
  readonly status: number;
  readonly code?: string;
  readonly requestId?: string;
  readonly problem?: Schemas["Problem"];

  constructor(status: number, problem?: Schemas["Problem"]) {
    super(problem?.detail || problem?.title || `Request failed (${status})`);
    this.name = "ApiError";
    this.status = status;
    this.problem = problem;
    this.code = problem?.code;
    this.requestId = problem?.request_id;
  }

  /** The request's field errors, as field name → message (from Huma's `errors`). */
  fieldErrors(): Record<string, string> {
    const out: Record<string, string> = {};
    for (const e of this.problem?.errors ?? []) {
      const field = e.location?.replace(/^body\./, "");
      if (field && e.message) out[field] = e.message;
    }
    return out;
  }
}

export const client = createClient<paths>({ baseUrl: API_URL, credentials: "same-origin" });

let unauthorized: (() => void) | undefined;

/** Called when the session ends under the page (expired, revoked). */
export function onUnauthorized(handler: (() => void) | undefined): void {
  unauthorized = handler;
}

client.use({
  onRequest({ request }) {
    // Every state-changing call carries this header: a cross-site form or
    // fetch can't set it, which is the API's CSRF check.
    request.headers.set("X-Requested-With", "nexiq");
    return request;
  },
  onResponse({ request, response }) {
    if (response.status === 401 && !new URL(request.url).pathname.startsWith("/v1/auth/")) {
      unauthorized?.();
    }
    return response;
  },
});

type Result<T> = { data?: T; error?: unknown; response: Response };

/** Returns the body of a successful call, or throws an ApiError. */
export async function unwrap<T>(call: Promise<Result<T>>): Promise<T> {
  const { data, error, response } = await call;
  if (!response.ok) {
    throw new ApiError(response.status, (error as Schemas["Problem"] | undefined) ?? undefined);
  }
  return data as T;
}

/** Collects every page of a collection, for screens that show whole lists. */
export async function all<T>(
  page: (cursor?: string) => Promise<Result<{ items: T[]; next_cursor?: string }>>,
  max = 100,
): Promise<T[]> {
  const out: T[] = [];
  let cursor: string | undefined;
  for (let i = 0; i < max; i++) {
    const res = await unwrap(page(cursor));
    out.push(...res.items);
    if (!res.next_cursor) break;
    cursor = res.next_cursor;
  }
  return out;
}

/** The page size used when a screen reads a whole collection. */
export const PAGE = 500;
