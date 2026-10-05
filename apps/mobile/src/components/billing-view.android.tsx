import { Box, Icon } from "@expo/ui/jetpack-compose";
import { background, clickable, clip, Shapes, size } from "@expo/ui/jetpack-compose/modifiers";
import { palette } from "@/theme/material";
import { M3Banner, M3Loading, M3Screen } from "@/components/m3";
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
import {
  addCardLabel,
  billingDay,
  billingStanding,
  formatMoney,
  invoiceLines,
  isSubscribed,
  planPrice,
} from "@/lib/billing";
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

/** A round tonal button on the hero card: opens the plan on the web. */
function OpenOnWeb({ onPress }: { onPress: () => void }) {
  return (
    <Box
      modifiers={[size(48, 48), clip(Shapes.Material.Cookie4Sided), background(palette.onPrimaryContainer), clickable(onPress)]}
      contentAlignment="center"
    >
      <Icon source={require("@/assets/icons/open_in_new.xml")} size={22} tint={palette.primaryContainer} />
    </Box>
  );
}

/** Its place in a connected run of n cards. */
function place(i: number, n: number): "top" | "middle" | "bottom" | undefined {
  if (n <= 1) return undefined;
  return i === 0 ? "top" : i === n - 1 ? "bottom" : "middle";
}

/**
 * Billing for Android, in Material 3 Expressive: the current plan on the
 * headline card with where it stands connected beneath it, then paying, then
 * usage and the bill history. iOS draws the same in `ios/billing-view.tsx`.
 */
export function BillingView({
  billing: b,
  invoices,
  owner,
  consoleURL,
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
  const due = invoices.filter((i) => i.status === "open");

  // Paying: the card first, or what's due and the card, in one connected run.
  const pay: { key: string; title: string; caption: string; icon: number; onPress: () => void }[] = [];
  if (owner && b.available) {
    if (b.status === "pending") {
      pay.push({
        key: "card",
        title: addCardLabel(b),
        caption: canPay ? "Securely with payments.lk" : "On the web, in Billing",
        icon: require("@/assets/icons/credit_card.xml"),
        onPress: canPay ? onAddCard : onOpenConsole,
      });
    }
    for (const inv of due) {
      pay.push({
        key: inv.id,
        title: `Pay ${formatMoney(inv.total_cents, inv.currency)}`,
        caption: `${inv.number || "Invoice"} · due since ${billingDay(inv.created_at)}`,
        icon: require("@/assets/icons/receipt_long.xml"),
        onPress: canPay ? () => onPayInvoice(inv) : onOpenConsole,
      });
    }
    if (subscribed || b.status === "past_due") {
      pay.push({
        key: "portal",
        title: "Manage payment",
        caption: "Card, receipts and what's due",
        icon: require("@/assets/icons/credit_card.xml"),
        onPress: canPay ? onManagePayment : onOpenConsole,
      });
    }
  }

  const usage = [
    { label: "Screens", used: b.usage.devices, limit: b.entitlements.device_limit, icon: require("@/assets/icons/monitor.xml") },
    { label: "Seats", used: b.usage.seats, limit: b.entitlements.seat_limit, icon: require("@/assets/icons/group.xml") },
  ];
  const latest = invoices[0];

  return screen(
    <>
      {/* The current plan and where it stands: one card in parts. */}
      <Card tone="hero" spacing={14} group={standing ? "top" : undefined}>
        <CardRow>
          <Grow>
            <CardCaption tone="hero">Current plan</CardCaption>
            <BigValue value={b.plan_detail.name} size={34} tone="hero" />
          </Grow>
          {consoleURL ? <OpenOnWeb onPress={onOpenConsole} /> : null}
        </CardRow>
        <CardRow>
          <StatusPill tone="hero" color={status.color} label={status.label} />
        </CardRow>
        <CardCaption tone="hero">
          {subscribed
            ? `${planPrice(b.plan_detail)} · ${b.subscription.cancel_at_period_end ? "ends" : "renews"} ${billingDay(b.subscription.current_period_end)}`
            : planPrice(b.plan_detail)}
        </CardCaption>
        <CardCaption tone="hero">Change the plan on the web, in Billing.</CardCaption>
      </Card>
      {standing ? (
        <Card tone="tonal" group="bottom" spacing={6}>
          <CardTitle tone="tonal">{standing.title}</CardTitle>
          <CardCaption tone="tonal">{standing.body}</CardCaption>
        </Card>
      ) : null}

      {pay.length ? <CardHeading title="Payment" /> : null}
      {pay.map((row, i) => (
        <Card key={row.key} group={place(i, pay.length)} onPress={busy ? undefined : row.onPress}>
          <CardRow>
            <IconBlob icon={row.icon} shape="cookie" emphasis={i === 0} size={44} />
            <Grow>
              <CardTitle>{row.title}</CardTitle>
              <CardCaption>{busy === row.key ? "Opening…" : row.caption}</CardCaption>
            </Grow>
            <Icon source={require("@/assets/icons/open_in_new.xml")} size={20} tint={palette.onSurfaceVariant} />
          </CardRow>
        </Card>
      ))}

      <CardHeading title="Usage" />
      {usage.map((u, i) => (
        <Card key={u.label} group={place(i, usage.length)}>
          <CardRow>
            <IconBlob icon={u.icon} shape="circle" size={44} />
            <Grow>
              <CardTitle>{u.label}</CardTitle>
              <CardCaption>{u.limit == null ? `${u.used} in use · unlimited` : `${u.used} of ${u.limit} in use`}</CardCaption>
            </Grow>
          </CardRow>
        </Card>
      ))}

      {/* Billing is for admins and owners: the history is theirs to see. */}
      <>
        <CardHeading title="Bills" />
        <Card onPress={onOpenHistory}>
          <CardRow>
            <IconBlob icon={require("@/assets/icons/receipt_long.xml")} shape="clover" size={44} />
            <Grow>
              <CardTitle>Bill history</CardTitle>
              <CardCaption>
                {latest
                  ? `${invoices.length} bill${invoices.length === 1 ? "" : "s"} · latest ${invoiceLines(latest).caption}`
                  : "No bills yet"}
              </CardCaption>
            </Grow>
            <Icon source={require("@/assets/icons/chevron_right.xml")} size={24} tint={palette.onSurfaceVariant} />
          </CardRow>
        </Card>
      </>
    </>,
  );
}
