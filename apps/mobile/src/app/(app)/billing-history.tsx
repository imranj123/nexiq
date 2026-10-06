import { useCallback, useState } from "react";
import { Platform } from "react-native";
import { useRouter } from "expo-router";
import * as WebBrowser from "expo-web-browser";
import { inAppBrowser } from "@/lib/in-app-browser";
import { BillingHistoryView } from "@/components/billing-history-view";
import { useRefresh } from "@/components/m3/use-refresh";
import { ApiError, getBilling, listInvoices, type Invoice } from "@/lib/api";
import { useAuth } from "@/lib/auth";
import { canPayHere } from "@/lib/billing";
import { useLiveRefresh } from "@/lib/live-refresh";
import { atLeast } from "@/lib/playlist";

/** Bill history, from Billing: every invoice, to read or pay. */
export default function BillingHistoryScreen() {
  const router = useRouter();
  const { me } = useAuth();
  const role = me?.role;
  const [invoices, setInvoices] = useState<Invoice[]>();
  const [canPay, setCanPay] = useState(false);
  const [busy, setBusy] = useState<string>();
  const [message, setMessage] = useState("");
  const [failed, setFailed] = useState<string>();

  const load = useCallback(async () => {
    try {
      const [b, list] = await Promise.all([
        getBilling(),
        // A cloud from before bill history has no invoices to list yet.
        listInvoices().catch((err: unknown) => {
          if (err instanceof ApiError && err.status === 404) return [];
          throw err;
        }),
      ]);
      setCanPay(atLeast(role, "owner") && canPayHere(b, Platform.OS));
      setInvoices(list);
      setFailed(undefined);
    } catch (err) {
      const text = err instanceof Error ? err.message : "Couldn't load the bill history";
      setInvoices((was) => {
        if (!was) setFailed(text);
        else setMessage(text);
        return was;
      });
    }
  }, [role]);
  useLiveRefresh(load, 60_000);
  const { refreshing, onRefresh } = useRefresh(load);

  const onPayInvoice = async (inv: Invoice) => {
    if (!inv.url) return;
    setBusy(inv.id);
    try {
      await WebBrowser.openBrowserAsync(inv.url, inAppBrowser());
      await load();
    } finally {
      setBusy(undefined);
    }
  };

  return (
    <BillingHistoryView
      invoices={invoices}
      canPay={canPay}
      busy={busy}
      onPayInvoice={(inv) => void onPayInvoice(inv)}
      onOpenInvoice={(inv) => inv.url && void WebBrowser.openBrowserAsync(inv.url, inAppBrowser())}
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
