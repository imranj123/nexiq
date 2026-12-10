import type { WebBrowserOpenOptions } from "expo-web-browser";
import { palette } from "@/theme/material";

/** #rrggbb from the palette's #rrggbb or #rrggbbaa (Android reads 8 digits as #aarrggbb). */
export function opaqueHex(color: string | undefined): string | undefined {
  const m = /^#([0-9a-f]{6})(?:[0-9a-f]{2})?$/i.exec(color ?? "");
  return m ? `#${m[1]}` : undefined;
}

/**
 * How billing pages (payments.lk's card and payment pages, invoices) open: as
 * a sheet over the app, in the app's own task (not a separate browser in
 * Recents), with the app's surface colour, so paying feels part of NEXIQ.
 * Card details are still entered on payments.lk's page: they never touch the
 * app, which is how payments.lk keeps cards safe.
 */
export function inAppBrowser(): WebBrowserOpenOptions {
  const surface = opaqueHex(palette.surface);
  return {
    createTask: false,
    enableBarCollapsing: true,
    showTitle: true,
    ...(surface ? { toolbarColor: surface, secondaryToolbarColor: surface } : {}),
  };
}
