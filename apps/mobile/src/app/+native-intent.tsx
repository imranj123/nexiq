import {
  managementPath,
  parseManagementLink,
  rememberManagementLink,
} from "@/lib/management-link";

/**
 * Deep links from outside the app:
 *
 * - A screen's setup QR code carries nexiq://setup?ssid=…&psk=…&pin=…&device=…;
 *   that opens the Add Screen sheet with the details filled in (not the Setup
 *   tab, which `/setup` would otherwise match).
 * - The "screen nearby" notification carries <scheme>:///add-screen?ble=<id>
 *   (modules/nexiq-ble); that opens the sheet on that screen over Bluetooth.
 * - A checkout or the billing portal returns to <scheme>://billing/return;
 *   that is Billing.
 */
export function redirectSystemPath({
  path,
}: {
  path: string;
  initial: boolean;
}): string {
  try {
    const url = new URL(path, "nexiq://app");
    const custom = url.protocol.startsWith("nexiq");
    const route = (
      custom && url.host ? `/${url.host}${url.pathname}` : url.pathname
    ).replace(/\/+$/, "");
    if (custom && route === "/manage") {
      const link = parseManagementLink(Object.fromEntries(url.searchParams));
      if (link) {
        rememberManagementLink(link);
        return managementPath(link);
      }
    }
    if (route === "/setup" && url.searchParams.has("pin")) {
      return `/add-screen${url.search}`;
    }
    // A checkout or the billing portal, opened from Billing, coming back:
    // to Billing, which re-reads the subscription.
    if (route === "/billing/return") {
      return "/billing";
    }
    if (route === "/add-screen" && url.searchParams.get("ble")) {
      return `/add-screen?ble=${encodeURIComponent(url.searchParams.get("ble")!)}`;
    }
  } catch {
    // Not a URL we know: let the router try it as is.
  }
  return path;
}
