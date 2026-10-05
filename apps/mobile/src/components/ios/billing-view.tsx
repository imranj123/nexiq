import { Button, ContentUnavailableView, Image, Text, VStack } from "@expo/ui/swift-ui";
import { buttonStyle, controlSize, font, foregroundStyle, frame } from "@expo/ui/swift-ui/modifiers";
import { palette } from "@/theme/material";
import { M3Skeleton } from "@/components/m3";
import type { Billing } from "@/lib/api";
import { billingStanding, formatMoney, isSubscribed, planPrice, subscribeLabel } from "@/lib/billing";
import type { BillingViewProps } from "../billing-view-types";
import { BigValue, Card, CardCaption, CardHeading, CardPage, CardRow, CardTitle, IconBubble, Spacer, StatusPill } from "./surfaces";
import { ButtonSpinner, FILL } from "./shared";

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

function day(iso?: string): string {
  return iso ? new Date(iso).toLocaleDateString(undefined, { dateStyle: "medium" }) : "—";
}

function invoiceStatus(status: string): string {
  return { paid: "Paid", open: "Due", void: "Void", uncollectible: "Unpaid" }[status] ?? "Draft";
}

/**
 * Billing for iOS, in the card language: the plan on the headline card,
 * where it stands, usage, the plans to buy, and invoices. A purchase opens
 * the provider's page in the system's authentication sheet.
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
            <CardCaption>Plan</CardCaption>
            <BigValue value={b.plan_detail.name} size={34} />
          </VStack>
          <Spacer />
          <IconBubble systemName="rosette" emphasis size={52} tone="hero" />
        </CardRow>
        <CardRow>
          <StatusPill tone="hero" color={status.color} label={status.label} />
          <Spacer />
        </CardRow>
        <CardCaption>
          {subscribed
            ? `${planPrice(b.plan_detail)} · ${b.subscription.cancel_at_period_end ? "ends" : "renews"} ${day(b.subscription.current_period_end)}`
            : planPrice(b.plan_detail)}
        </CardCaption>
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

      {owner && subscribed && b.can_manage ? (
        <Button onPress={onManage} modifiers={[buttonStyle("glass"), controlSize("large"), frame({ maxWidth: FILL })]}>
          {busy === "portal" ? (
            <ButtonSpinner prominent={false} />
          ) : (
            <Text modifiers={[font({ weight: "semibold" }), frame({ maxWidth: FILL })]}>Manage Subscription</Text>
          )}
        </Button>
      ) : null}

      {!subscribed && b.plans.length > 0 ? (
        <>
          <CardHeading title="Plans" count={b.plans.length} />
          {!canBuy ? (
            <Card>
              <CardTitle>{owner ? "Subscribe on the Web" : "An Owner Subscribes"}</CardTitle>
              <CardCaption>
                {owner ? "Choose or change your plan in Billing on the web console." : "Owners choose the plan, here or on the web."}
              </CardCaption>
            </Card>
          ) : null}
          {b.plans.map((p) => (
            <Card key={p.id} spacing={10}>
              <CardRow>
                <VStack alignment="leading" spacing={2}>
                  <CardTitle>{p.name}</CardTitle>
                  <CardCaption>{planPrice(p)}</CardCaption>
                </VStack>
                <Spacer />
                {p.id === b.plan ? <StatusPill label="Current" /> : null}
              </CardRow>
              <CardCaption>
                {[p.device_limit == null ? "Unlimited screens" : `Up to ${p.device_limit} screens`, p.trial_days > 0 ? `${p.trial_days}-day free trial` : ""]
                  .filter(Boolean)
                  .join(" · ")}
              </CardCaption>
              {canBuy ? (
                <Button onPress={() => onBuy(p)} modifiers={[buttonStyle("glassProminent"), controlSize("large"), frame({ maxWidth: FILL })]}>
                  {busy === p.id ? (
                    <ButtonSpinner />
                  ) : (
                    <Text modifiers={[font({ weight: "semibold" }), frame({ maxWidth: FILL })]}>{subscribeLabel(b, p)}</Text>
                  )}
                </Button>
              ) : null}
            </Card>
          ))}
        </>
      ) : null}

      {b.can_manage ? (
        <>
          <CardHeading title="Invoices" count={invoices.length || undefined} />
          <Card>
            {invoices.length === 0 ? (
              <CardCaption>No invoices yet.</CardCaption>
            ) : (
              invoices.map((inv) => (
                <Button key={inv.id} onPress={() => onOpenInvoice(inv)} modifiers={[buttonStyle("plain")]}>
                  <CardRow>
                    <IconBubble systemName="doc.text" size={36} />
                    <VStack alignment="leading" spacing={2}>
                      <CardTitle>{`${formatMoney(inv.total_cents, inv.currency)} · ${inv.number || "Invoice"}`}</CardTitle>
                      <CardCaption>{`${day(inv.created_at)} · ${invoiceStatus(inv.status)}`}</CardCaption>
                    </VStack>
                    <Spacer />
                    {inv.url ? (
                      <Image
                        systemName="arrow.up.right"
                        modifiers={[font({ textStyle: "footnote", weight: "semibold" }), foregroundStyle({ type: "hierarchical", style: "tertiary" })]}
                      />
                    ) : null}
                  </CardRow>
                </Button>
              ))
            )}
          </Card>
        </>
      ) : null}
    </CardPage>
  );
}
