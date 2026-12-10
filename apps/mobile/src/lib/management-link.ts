export type ManagementLink = { device: string; nonce: string };

export function parseManagementLink(
  params: Record<string, string | string[] | undefined>,
): ManagementLink | null {
  const device = typeof params.device === "string" ? params.device : "";
  const nonce = typeof params.nonce === "string" ? params.nonce : "";
  if (
    !/^[A-Za-z0-9_-]{1,64}$/.test(device) ||
    !/^[A-Za-z0-9_-]{42}[AEIMQUYcgkosw048]$/.test(nonce)
  )
    return null;
  return { device, nonce };
}

// A login redirect may temporarily replace the scanned route. Keep its public
// challenge in memory only, bounded by the TV's two-minute challenge lifetime.
let pending: { link: ManagementLink; until: number } | null = null;
export function rememberManagementLink(link: ManagementLink) {
  pending = { link, until: Date.now() + 120_000 };
}
export function takeManagementLink(): ManagementLink | null {
  const next = pending;
  pending = null;
  return next && next.until > Date.now() ? next.link : null;
}
export function managementPath(link: ManagementLink): string {
  return `/manage-screen?device=${encodeURIComponent(link.device)}&nonce=${encodeURIComponent(link.nonce)}`;
}
