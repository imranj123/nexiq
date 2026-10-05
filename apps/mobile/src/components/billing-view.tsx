import { M3Banner, M3Button, M3Loading, M3Row, M3Screen, M3Section } from "@/components/m3";
import { billingStanding, formatMoney, isSubscribed, planPrice, subscribeLabel } from "@/lib/billing";
import type { BillingViewProps } from "./billing-view-types";

function day(iso?: string): string {
  return iso ? new Date(iso).toLocaleDateString(undefined, { dateStyle: "medium" }) : "—";
}

/** Billing from the kit, for the web build. */
export function BillingView({
  billing: b,
  invoices,
  owner,
  canBuy,
  busy,
  onBuy,
  onManage,
  onOpenInvoice,
  onBack,
  message,
  onDismissMessage,
  onRetry,
  refreshing,
  onRefresh,
  failed,
}: BillingViewProps) {
  if (!b) {
    return (
      <M3Screen title="Billing" onBack={onBack}>
        {failed ? <M3Banner message={failed} onRetry={onRetry} /> : <M3Loading label="Loading billing" />}
      </M3Screen>
    );
  }
  const standing = billingStanding(b);
  const subscribed = isSubscribed(b);
  return (
    <M3Screen
      title="Billing"
      onBack={onBack}
      busy={!!busy}
      refreshing={refreshing}
      onRefresh={onRefresh}
      snackbar={{ message, actionLabel: "Retry", onAction: onRetry, onDismiss: onDismissMessage }}
    >
      <M3Section label="Plan" />
      <M3Row index={0} count={standing ? 2 : 1} title={b.plan_detail.name} meta={planPrice(b.plan_detail)} />
      {standing ? <M3Row index={1} count={2} title={standing.title} meta={standing.body} /> : null}
      <M3Section label="Usage" />
      <M3Row
        index={0}
        count={2}
        title="Screens"
        meta={b.entitlements.device_limit == null ? `${b.usage.devices} in use` : `${b.usage.devices} of ${b.entitlements.device_limit}`}
      />
      <M3Row
        index={1}
        count={2}
        title="Seats"
        meta={b.entitlements.seat_limit == null ? `${b.usage.seats} in use` : `${b.usage.seats} of ${b.entitlements.seat_limit}`}
      />
      {owner && subscribed && b.can_manage ? (
        <M3Button title="Manage subscription" variant="outlined" loading={busy === "portal"} onPress={onManage} />
      ) : null}
      {!subscribed && b.plans.length > 0 ? (
        <>
          <M3Section label="Plans" />
          {b.plans.map((p, i) => (
            <M3Row key={p.id} index={i} count={b.plans.length} title={p.name} meta={planPrice(p)} />
          ))}
          {canBuy
            ? b.plans.map((p) => (
                <M3Button key={p.id} title={`${subscribeLabel(b, p)}: ${p.name}`} loading={busy === p.id} onPress={() => onBuy(p)} />
              ))
            : null}
        </>
      ) : null}
      {b.can_manage && invoices.length > 0 ? (
        <>
          <M3Section label="Invoices" />
          {invoices.map((inv, i) => (
            <M3Row
              key={inv.id}
              index={i}
              count={invoices.length}
              title={`${formatMoney(inv.total_cents, inv.currency)} · ${inv.number || "Invoice"}`}
              meta={day(inv.created_at)}
              onPress={inv.url ? () => onOpenInvoice(inv) : undefined}
            />
          ))}
        </>
      ) : null}
    </M3Screen>
  );
}
