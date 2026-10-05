import { M3Banner, M3Button, M3Loading, M3Row, M3Screen, M3Section } from "@/components/m3";
import { addCardLabel, billingDay, billingStanding, formatMoney, isSubscribed, planPrice } from "@/lib/billing";
import type { BillingViewProps } from "./billing-view-types";

/** Billing from the kit, for the web build. */
export function BillingView({
  billing: b,
  invoices,
  owner,
  canPay,
  busy,
  onAddCard,
  onManagePayment,
  onPayInvoice,
  onOpenConsole,
  onOpenHistory,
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
  const due = invoices.filter((i) => i.status === "open");
  return (
    <M3Screen
      title="Billing"
      onBack={onBack}
      busy={!!busy}
      refreshing={refreshing}
      onRefresh={onRefresh}
      snackbar={{ message, actionLabel: "Retry", onAction: onRetry, onDismiss: onDismissMessage }}
    >
      <M3Section label="Current plan" />
      <M3Row
        index={0}
        count={standing ? 2 : 1}
        title={b.plan_detail.name}
        meta={
          subscribed
            ? `${planPrice(b.plan_detail)} · renews ${billingDay(b.subscription.current_period_end)}`
            : planPrice(b.plan_detail)
        }
        onPress={b.console_url ? onOpenConsole : undefined}
      />
      {standing ? <M3Row index={1} count={2} title={standing.title} meta={standing.body} /> : null}
      {owner && b.available ? (
        <>
          <M3Section label="Payment" />
          {b.status === "pending" ? (
            <M3Button title={addCardLabel(b)} loading={busy === "card"} onPress={canPay ? onAddCard : onOpenConsole} />
          ) : null}
          {due.map((inv) => (
            <M3Button
              key={inv.id}
              title={`Pay ${formatMoney(inv.total_cents, inv.currency)}`}
              loading={busy === inv.id}
              onPress={canPay ? () => onPayInvoice(inv) : onOpenConsole}
            />
          ))}
          {subscribed || b.status === "past_due" ? (
            <M3Button title="Manage payment" variant="outlined" loading={busy === "portal"} onPress={canPay ? onManagePayment : onOpenConsole} />
          ) : null}
        </>
      ) : null}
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
      {b.can_manage ? (
        <>
          <M3Section label="Bills" />
          <M3Row index={0} count={1} title="Bill history" meta={`${invoices.length} bills`} onPress={onOpenHistory} />
        </>
      ) : null}
    </M3Screen>
  );
}
