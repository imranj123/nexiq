// Where to go after a sign-in hands over to another host: a claim link on
// app. continues in the organization's console.

/** A path on this host to go to after signing in, never another site. */
export function safeNext(next: string | null): string {
  if (!next || !next.startsWith("/") || next.startsWith("//") || next.startsWith("/\\")) return "/";
  return next;
}

/** Adds where to go after the hand-off (only handoff links carry it on). */
export function withNext(url: string, next: string): string {
  const u = new URL(url, window.location.href);
  if (u.pathname !== "/auth/handoff") return url;
  u.searchParams.set("next", next);
  return u.toString();
}
