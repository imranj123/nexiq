import { Button, ContentUnavailableView, Image, VStack } from "@expo/ui/swift-ui";
import { buttonStyle, controlSize, font, foregroundStyle, frame } from "@expo/ui/swift-ui/modifiers";
import type { SFSymbol } from "sf-symbols-typescript";
import { palette } from "@/theme/material";
import { M3Skeleton } from "@/components/m3";
import type { Billing } from "@/lib/api";
import { addCardLabel, billingDay, billingStanding, formatMoney, invoiceLines, isSubscribed, planPrice } from "@/lib/billing";
import type { BillingViewProps } from "../billing-view-types";
import { BigValue, Card, CardCaption, CardHeading, CardPage, CardRow, CardTitle, IconBubble, Spacer, StatusPill } from "./surfaces";
import { FILL } from "./shared";

const ONLINE = "#34c759";

function statusLabel(b: Billing): { label: string; color: string } {
  switch (b.status) {
    case "pending":
      return { label: "Card Needed", color: palette.tertiary };
    case "trialing":
      return { label: "Trial", color: palette.primary };
    case "active":
      return { label: "Active", color: ONLINE };
    case "past_due":
      return { label: "Past Due", color: palette.error };
    case "canceled":
      return { label: "Canceled", color: palette.error };
  }
  return { label: "Not Billed", color: palette.onSurfaceVariant };
}

const chevron = (name: SFSymbol = "chevron.right") => (
  <Image
    systemName={name}
    modifiers={[font({ textStyle: "footnote", weight: "semibold" }), foregroundStyle({ type: "hierarchical", style: "tertiary" })]}
  />
);

/**
 * Billing for iOS, in the card language: the current plan on the headline
 * card (with the web billing page a tap away), paying, usage, and the bill
 * history.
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
  message,
  onDismissMessage,
  onRetry,
  refreshing,
  onRefresh,
  failed,
}: BillingViewProps) {
  if (!b) {
    return (
      <CardPage title="Billing">
        {failed ? (
          <>
            <ContentUnavailableView title="Can’t Load Billing" systemImage="creditcard.trianglebadge.exclamationmark" description={failed} />
            <Button label="Try Again" onPress={onRetry} modifiers={[buttonStyle("glass"), controlSize("large"), frame({ maxWidth: FILL })]} />
          </>
        ) : (
          <M3Skeleton variant="cards" />
        )}
      </CardPage>
    );
  }

  const standing = billingStanding(b);
  const subscribed = isSubscribed(b);
  const status = statusLabel(b);
  const due = invoices.filter((i) => i.status === "open");
  const pay: { key: string; title: string; caption: string; symbol: SFSymbol; onPress: () => void }[] = [];
  if (owner && b.available) {
    if (b.status === "pending") {
      pay.push({
        key: "card",
        title: addCardLabel(b),
        caption: canPay ? "Securely with payments.lk" : "On the web, in Billing",
        symbol: "creditcard",
        onPress: canPay ? onAddCard : onOpenConsole,
      });
    }
    for (const inv of due) {
      pay.push({
        key: inv.id,
        title: `Pay ${formatMoney(inv.total_cents, inv.currency)}`,
        caption: `${inv.number || "Invoice"} · due since ${billingDay(inv.created_at)}`,
        symbol: "doc.text",
        onPress: canPay ? () => onPayInvoice(inv) : onOpenConsole,
      });
    }
    if (subscribed || b.status === "past_due") {
      pay.push({
        key: "portal",
        title: "Manage Payment",
        caption: "Card, receipts and what’s due",
        symbol: "creditcard",
        onPress: canPay ? onManagePayment : onOpenConsole,
      });
    }
  }
  const latest = invoices[0];

  return (
    <CardPage
      title="Billing"
      subtitle={b.plan_detail.name}
      refreshing={refreshing}
      onRefresh={onRefresh}
      snackbar={{ message, actionLabel: "Retry", onAction: onRetry, onDismiss: onDismissMessage }}
    >
      <Card tone="hero" spacing={12}>
        <CardRow>
          <VStack alignment="leading" spacing={2}>
            <CardCaption>Current Plan</CardCaption>
            <BigValue value={b.plan_detail.name} size={34} />
          </VStack>
          <Spacer />
          {consoleURL ? (
            <Button onPress={onOpenConsole} modifiers={[buttonStyle("glass"), controlSize("large")]}>
              <Image systemName="arrow.up.right" modifiers={[font({ weight: "semibold" })]} />
            </Button>
          ) : null}
        </CardRow>
        <CardRow>
          <StatusPill tone="hero" color={status.color} label={status.label} />
          <Spacer />
        </CardRow>
        <CardCaption>
          {subscribed
            ? `${planPrice(b.plan_detail)} · ${b.subscription.cancel_at_period_end ? "ends" : "renews"} ${billingDay(b.subscription.current_period_end)}`
            : planPrice(b.plan_detail)}
        </CardCaption>
        <CardCaption>Change the plan on the web, in Billing.</CardCaption>
      </Card>

      {standing ? (
        <Card>
          <CardRow>
            <IconBubble systemName={b.status === "pending" ? "creditcard" : "exclamationmark.circle"} size={40} />
            <VStack alignment="leading" spacing={2}>
              <CardTitle>{standing.title}</CardTitle>
              <CardCaption>{standing.body}</CardCaption>
            </VStack>
            <Spacer />
          </CardRow>
        </Card>
      ) : null}

      {pay.length ? (
        <>
          <CardHeading title="Payment" />
          <Card>
            {pay.map((row, i) => (
              <Button key={row.key} onPress={busy ? undefined : row.onPress} modifiers={[buttonStyle("plain")]}>
                <CardRow>
                  <IconBubble systemName={row.symbol} emphasis={i === 0} size={40} />
                  <VStack alignment="leading" spacing={2}>
                    <CardTitle>{row.title}</CardTitle>
                    <CardCaption>{busy === row.key ? "Opening…" : row.caption}</CardCaption>
                  </VStack>
                  <Spacer />
                  {chevron("arrow.up.right")}
                </CardRow>
              </Button>
            ))}
          </Card>
        </>
      ) : null}

      <CardHeading title="Usage" />
      <Card>
        <CardRow>
          <IconBubble systemName="tv" size={40} />
          <VStack alignment="leading" spacing={2}>
            <CardTitle>Screens</CardTitle>
            <CardCaption>
              {b.entitlements.device_limit == null
                ? `${b.usage.devices} in use · unlimited`
                : `${b.usage.devices} of ${b.entitlements.device_limit} in use`}
            </CardCaption>
          </VStack>
          <Spacer />
        </CardRow>
        <CardRow>
          <IconBubble systemName="person.2" size={40} />
          <VStack alignment="leading" spacing={2}>
            <CardTitle>Seats</CardTitle>
            <CardCaption>
              {b.entitlements.seat_limit == null ? `${b.usage.seats} in use · unlimited` : `${b.usage.seats} of ${b.entitlements.seat_limit} in use`}
            </CardCaption>
          </VStack>
          <Spacer />
        </CardRow>
      </Card>

      {/* Billing is for admins and owners: the history is theirs to see. */}
      <>
        <CardHeading title="Bills" />
        <Card onPress={onOpenHistory}>
          <CardRow>
            <IconBubble systemName="doc.text" size={40} />
            <VStack alignment="leading" spacing={2}>
              <CardTitle>Bill History</CardTitle>
              <CardCaption>
                {latest
                  ? `${invoices.length} bill${invoices.length === 1 ? "" : "s"} · latest ${invoiceLines(latest).caption}`
                  : "No bills yet"}
              </CardCaption>
            </VStack>
            <Spacer />
            {chevron()}
          </CardRow>
        </Card>
      </>
    </CardPage>
  );
}
