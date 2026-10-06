import { useCallback, useRef, useState } from "react";
import { Platform } from "react-native";
import { useRouter } from "expo-router";
import Constants from "expo-constants";
import * as WebBrowser from "expo-web-browser";
import { inAppBrowser } from "@/lib/in-app-browser";
import { BillingView } from "@/components/billing-view";
import { useRefresh } from "@/components/m3/use-refresh";
import {
  getBilling,
  getCloudApiUrl,
  listInvoices,
  openBillingPortal,
  startCheckout,
  type Billing,
  type Invoice,
} from "@/lib/api";
import { useAuth } from "@/lib/auth";
import { canPayHere, checkoutDone, consoleBillingURL, returnScheme, waitForBilling } from "@/lib/billing";
import { useLiveRefresh } from "@/lib/live-refresh";
import { atLeast } from "@/lib/playlist";

/**
 * Billing, from More (admins and owners): the current plan, what's due, and
 * paying it. A payment opens the provider's page in the system's browser
 * sheet, and the result arrives by webhook, so the screen re-reads billing
 * until it shows. The plan is changed in the org console on the web.
 */
export default function BillingScreen() {
  const router = useRouter();
  const { me } = useAuth();
  const owner = atLeast(me?.role, "owner");
  const [billing, setBilling] = useState<Billing>();
  const [invoices, setInvoices] = useState<Invoice[]>([]);
  const [message, setMessage] = useState("");
  const [failed, setFailed] = useState<string>();
  const [busy, setBusy] = useState<string>();
  const busyRef = useRef(false);

  const readInvoices = useCallback(async (b: Billing) => {
    if (b.can_manage) setInvoices(await listInvoices().catch(() => []));
  }, []);

  const load = useCallback(async () => {
    if (busyRef.current) return;
    try {
      const b = await getBilling();
      setBilling(b);
      setFailed(undefined);
      await readInvoices(b);
    } catch (err) {
      const text = err instanceof Error ? err.message : "Couldn't load billing";
      setBilling((was) => {
        if (!was) setFailed(text);
        else setMessage(text);
        return was;
      });
    }
  }, [readInvoices]);
  useLiveRefresh(load, 30_000);
  const { refreshing, onRefresh } = useRefresh(load);

  /** Opens a provider page, then waits for what it did to arrive. */
  const visit = useCallback(
    async (key: string, open: () => Promise<string>, returns = true) => {
      if (!billing || busyRef.current) return;
      busyRef.current = true;
      setBusy(key);
      setMessage("");
      try {
        const url = await open();
        if (returns) {
          const scheme = returnScheme(Constants.expoConfig?.scheme);
          await WebBrowser.openAuthSessionAsync(url, `${scheme}://billing/return`, inAppBrowser());
        } else {
          await WebBrowser.openBrowserAsync(url, inAppBrowser());
        }
        const { billing: after, changed } = await waitForBilling(billing, getBilling, { timeout: returns ? 60_000 : 20_000 });
        setBilling(after);
        await readInvoices(after);
        // Still pending is worth saying even though the subscription changed
        // underneath; any other change says what it became, or nothing.
        const said = changed || after.status === "pending" ? checkoutDone(after) : undefined;
        if (said) setMessage(said);
      } catch (err) {
        setMessage(err instanceof Error ? err.message : "Couldn't open the payment page");
      } finally {
        busyRef.current = false;
        setBusy(undefined);
      }
    },
    [billing, readInvoices],
  );

  const consoleURL = consoleBillingURL(billing?.console_url, getCloudApiUrl(), me?.org?.slug);
  const onOpenConsole = () => {
    if (!consoleURL) return;
    void WebBrowser.openBrowserAsync(consoleURL, inAppBrowser()).then(() => void load());
  };

  return (
    <BillingView
      billing={billing}
      invoices={invoices}
      owner={owner}
      consoleURL={consoleURL}
      canPay={!!billing && owner && canPayHere(billing, Platform.OS)}
      busy={busy}
      onAddCard={() => billing && void visit("card", () => startCheckout(billing.plan))}
      onManagePayment={() => void visit("portal", openBillingPortal)}
      onPayInvoice={(inv) => inv.url && void visit(inv.id, async () => inv.url!, false)}
      onOpenInvoice={(inv) => inv.url && void WebBrowser.openBrowserAsync(inv.url, inAppBrowser())}
      onOpenConsole={onOpenConsole}
      onOpenHistory={() => router.push("/(app)/billing-history" as never)}
      onBack={router.back}
      message={message}
      onDismissMessage={() => setMessage("")}
      onRetry={() => void load()}
      refreshing={refreshing}
      onRefresh={onRefresh}
      failed={failed}
    />
  );
}
