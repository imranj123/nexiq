import { Column, Icon } from "@expo/ui/jetpack-compose";
import { fillMaxWidth } from "@expo/ui/jetpack-compose/modifiers";
import { palette } from "@/theme/material";
import { M3Banner, M3Button, M3Loading, M3Screen } from "@/components/m3";
import {
  BigValue,
  Card,
  CardCaption,
  CardHeading,
  CardRow,
  CardTitle,
  Grow,
  IconBlob,
  StatusPill,
  stateColors,
} from "@/components/m3/cards.android";
import { billingStanding, formatMoney, isSubscribed, planPrice, subscribeLabel } from "@/lib/billing";
import type { Billing } from "@/lib/api";
import type { BillingViewProps } from "./billing-view-types";

/** The status as a pill: what the owner reads at a glance. */
function statusLabel(b: Billing): { label: string; color: string } {
  switch (b.status) {
    case "pending":
      return { label: "Card needed", color: palette.tertiary };
    case "trialing":
      return { label: "Trial", color: palette.primary };
    case "active":
      return { label: "Active", color: stateColors().online };
    case "past_due":
      return { label: "Past due", color: palette.error };
    case "canceled":
      return { label: "Canceled", color: palette.error };
  }
  return { label: "Not billed", color: palette.onSurfaceVariant };
}

function day(iso?: string): string {
  return iso ? new Date(iso).toLocaleDateString(undefined, { dateStyle: "medium" }) : "—";
}

/**
 * Billing for Android, in the card language: the plan on the headline card
 * with where it stands connected beneath it, usage as one connected run,
 * the plans to buy, and invoices. iOS draws the same in `ios/billing-view.tsx`.
 */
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
  const screen = (children: React.ReactNode) => (
    <M3Screen
      title="Billing"
      onBack={onBack}
      busy={!!busy}
      refreshing={refreshing}
      onRefresh={onRefresh}
      snackbar={{ message, actionLabel: "Retry", onAction: onRetry, onDismiss: onDismissMessage }}
    >
      {children}
    </M3Screen>
  );
  if (failed && !b) return screen(<M3Banner message={failed} onRetry={onRetry} />);
  if (!b) return screen(<M3Loading label="Loading billing" />);

  const standing = billingStanding(b);
  const subscribed = isSubscribed(b);
  const status = statusLabel(b);
  const buyable = !subscribed && b.plans.length > 0;
  const usage: { label: string; used: number; limit?: number | null; icon: number }[] = [
    { label: "Screens", used: b.usage.devices, limit: b.entitlements.device_limit, icon: require("@/assets/icons/monitor.xml") },
    { label: "Seats", used: b.usage.seats, limit: b.entitlements.seat_limit, icon: require("@/assets/icons/group.xml") },
  ];

  return screen(
    <>
      {/* The plan and where it stands are one card in parts. */}
      <Card tone="hero" spacing={14} group={standing ? "top" : undefined}>
        <CardRow>
          <Grow>
            <CardCaption tone="hero">Plan</CardCaption>
            <BigValue value={b.plan_detail.name} size={36} tone="hero" />
          </Grow>
          <IconBlob icon={require("@/assets/icons/workspace_premium.xml")} shape="sunny" emphasis size={56} tone="hero" />
        </CardRow>
        <CardRow>
          <StatusPill tone="hero" color={status.color} label={status.label} />
        </CardRow>
        <CardCaption tone="hero">
          {subscribed
            ? `${planPrice(b.plan_detail)} · ${b.subscription.cancel_at_period_end ? "ends" : "renews"} ${day(b.subscription.current_period_end)}`
            : planPrice(b.plan_detail)}
        </CardCaption>
      </Card>
      {standing ? (
        <Card tone="tonal" group="bottom" spacing={6}>
          <CardTitle tone="tonal">{standing.title}</CardTitle>
          <CardCaption tone="tonal">{standing.body}</CardCaption>
        </Card>
      ) : null}

      <CardHeading title="Usage" />
      {usage.map((u, i) => (
        <Card key={u.label} group={i === 0 ? "top" : "bottom"}>
          <CardRow>
            <IconBlob icon={u.icon} shape="circle" size={44} />
            <Grow>
              <CardTitle>{u.label}</CardTitle>
              <CardCaption>{u.limit == null ? `${u.used} in use · unlimited` : `${u.used} of ${u.limit} in use`}</CardCaption>
            </Grow>
          </CardRow>
        </Card>
      ))}

      {owner && subscribed && b.can_manage ? (
        <Card onPress={onManage}>
          <CardRow>
            <IconBlob icon={require("@/assets/icons/credit_card.xml")} shape="cookie" size={44} />
            <Grow>
              <CardTitle>Manage subscription</CardTitle>
              <CardCaption>Card, plan and cancellation</CardCaption>
            </Grow>
            <Icon source={require("@/assets/icons/open_in_new.xml")} size={20} tint={palette.onSurfaceVariant} />
          </CardRow>
        </Card>
      ) : null}

      {buyable ? (
        <>
          <CardHeading title="Plans" count={b.plans.length} />
          {!canBuy ? (
            <Card tone="tonal" spacing={6}>
              <CardTitle tone="tonal">{owner ? "Subscribe on the web" : "An owner subscribes"}</CardTitle>
              <CardCaption tone="tonal">
                {owner
                  ? "Choose or change your plan in Billing on the web console."
                  : "Owners choose the plan, here or on the web."}
              </CardCaption>
            </Card>
          ) : null}
          {b.plans.map((p, i) => (
            <Card key={p.id} group={b.plans.length === 1 ? undefined : i === 0 ? "top" : i === b.plans.length - 1 ? "bottom" : "middle"} spacing={10}>
              <CardRow>
                <Grow>
                  <CardTitle>{p.name}</CardTitle>
                  <CardCaption>{planPrice(p)}</CardCaption>
                </Grow>
                {p.id === b.plan ? <StatusPill label="Current" /> : null}
              </CardRow>
              <CardCaption>
                {[
                  p.device_limit == null ? "Unlimited screens" : `Up to ${p.device_limit} screens`,
                  p.trial_days > 0 ? `${p.trial_days}-day free trial` : "",
                ]
                  .filter(Boolean)
                  .join(" · ")}
              </CardCaption>
              {canBuy ? (
                <Column modifiers={[fillMaxWidth()]}>
                  <M3Button title={subscribeLabel(b, p)} loading={busy === p.id} onPress={() => onBuy(p)} />
                </Column>
              ) : null}
            </Card>
          ))}
        </>
      ) : null}

      {b.can_manage ? (
        <>
          <CardHeading title="Invoices" count={invoices.length || undefined} />
          {invoices.length === 0 ? (
            <Card>
              <CardCaption>No invoices yet.</CardCaption>
            </Card>
          ) : (
            invoices.map((inv, i) => (
              <Card
                key={inv.id}
                onPress={inv.url ? () => onOpenInvoice(inv) : undefined}
                group={invoices.length === 1 ? undefined : i === 0 ? "top" : i === invoices.length - 1 ? "bottom" : "middle"}
              >
                <CardRow>
                  <IconBlob icon={require("@/assets/icons/receipt_long.xml")} shape="circle" size={40} />
                  <Grow>
                    <CardTitle>{`${formatMoney(inv.total_cents, inv.currency)} · ${inv.number || "Invoice"}`}</CardTitle>
                    <CardCaption>{`${day(inv.created_at)} · ${invoiceStatus(inv.status)}`}</CardCaption>
                  </Grow>
                  {inv.url ? <Icon source={require("@/assets/icons/open_in_new.xml")} size={20} tint={palette.onSurfaceVariant} /> : null}
                </CardRow>
              </Card>
            ))
          )}
        </>
      ) : null}
    </>,
  );
}

function invoiceStatus(status: string): string {
  switch (status) {
    case "paid":
      return "Paid";
    case "open":
      return "Due";
    case "void":
      return "Void";
    case "uncollectible":
      return "Unpaid";
  }
  return "Draft";
}
