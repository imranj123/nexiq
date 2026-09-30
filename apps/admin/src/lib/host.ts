// What the page was loaded on. The cloud serves /config.js (loaded before the
// app) with the host's kind; without it — tests, a stale proxy — the page
// assumes the single-host development mode.
export type HostKind = "platform" | "public" | "tenant" | "api" | "unknown";

export interface HostConfig {
  kind: HostKind;
  slug?: string;
  app_url: string;
  admin_url: string;
  /** Set on app. while self-serve signup is on. */
  signup?: {
    /** Cloudflare Turnstile's site key; absent: no challenge (development). */
    turnstile_site_key?: string;
    /** The version of the terms a signup accepts. */
    terms_version: string;
  };
}

declare global {
  interface Window {
    __NEXIQ__?: HostConfig;
  }
}

export function hostConfig(): HostConfig {
  return window.__NEXIQ__ ?? { kind: "api", app_url: "", admin_url: "" };
}
