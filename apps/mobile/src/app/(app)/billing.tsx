import { useCallback, useRef, useState } from "react";
import { Platform } from "react-native";
import { useRouter } from "expo-router";
import Constants from "expo-constants";
import * as WebBrowser from "expo-web-browser";
import { BillingView } from "@/components/billing-view";
import { useRefresh } from "@/components/m3/use-refresh";
import {
  getBilling,
  listInvoices,
  openBillingPortal,
  startCheckout,
  type Billing,
  type BillingPlan,
  type Invoice,
} from "@/lib/api";
import { useAuth } from "@/lib/auth";
import { canBuyHere, checkoutDone, returnScheme, waitForBilling } from "@/lib/billing";
import { useLiveRefresh } from "@/lib/live-refresh";
import { atLeast } from "@/lib/playlist";

/**
 * Billing, from More (admins and owners). A purchase opens the provider's
 * page in the system's browser sheet, which comes back to
 * <scheme>://billing/return; the subscription then arrives by webhook, so
 * the screen re-reads billing until it shows.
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

  const load = useCallback(async () => {
    if (busyRef.current) return;
    try {
      const b = await getBilling();
      setBilling(b);
      setFailed(undefined);
      if (b.can_manage) setInvoices(await listInvoices().catch(() => []));
    } catch (err) {
      const text = err instanceof Error ? err.message : "Couldn't load billing";
      setBilling((was) => {
        if (!was) setFailed(text);
        else setMessage(text);
        return was;
      });
    }
  }, []);
  useLiveRefresh(load, 30_000);
  const { refreshing, onRefresh } = useRefresh(load);

  /** Opens the provider's page, then waits for what it did to arrive. */
  const visit = useCallback(
    async (key: string, open: () => Promise<string>) => {
      if (!billing || busyRef.current) return;
      busyRef.current = true;
      setBusy(key);
      setMessage("");
      try {
        const url = await open();
        const scheme = returnScheme(Constants.expoConfig?.scheme);
        await WebBrowser.openAuthSessionAsync(url, `${scheme}://billing/return`);
        const { billing: after, changed } = await waitForBilling(billing, getBilling);
        setBilling(after);
        if (after.can_manage) setInvoices(await listInvoices().catch(() => []));
        if (changed) setMessage(checkoutDone(after));
      } catch (err) {
        setMessage(err instanceof Error ? err.message : "Couldn't open billing");
      } finally {
        busyRef.current = false;
        setBusy(undefined);
      }
    },
    [billing],
  );

  const onBuy = (plan: BillingPlan) => void visit(plan.id, () => startCheckout(plan.id));
  const onManage = () => void visit("portal", openBillingPortal);
  const onOpenInvoice = (invoice: Invoice) => {
    if (invoice.url) void WebBrowser.openBrowserAsync(invoice.url);
  };

  return (
    <BillingView
      billing={billing}
      invoices={invoices}
      owner={owner}
      canBuy={!!billing && owner && canBuyHere(billing, Platform.OS)}
      busy={busy}
      onBuy={onBuy}
      onManage={onManage}
      onOpenInvoice={onOpenInvoice}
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
