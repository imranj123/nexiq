import { setNonce } from "get-nonce";

// The cloud serves each page with a fresh CSP nonce for <style> elements
// (style-src 'self' 'nonce-…'): the few that libraries insert at run time
// (Radix's scroll lock, its select and scroll-area viewports) carry it.
let nonce: string | undefined;

export function cspNonce(): string | undefined {
  if (nonce === undefined) {
    const value = document.querySelector<HTMLMetaElement>('meta[name="csp-nonce"]')?.content ?? "";
    // The placeholder survives only when no server filled it in (Vite dev).
    nonce = value && !value.startsWith("__") ? value : "";
    if (nonce) setNonce(nonce);
  }
  return nonce || undefined;
}
