import { Icon } from "@expo/ui/jetpack-compose";
import { palette } from "@/theme/material";
import { M3Banner, M3Button, M3Empty, M3Loading, M3Screen } from "@/components/m3";
import { Card, CardCaption, CardRow, CardTitle, Grow, IconBlob } from "@/components/m3/cards.android";
import { invoiceLines } from "@/lib/billing";
import type { BillingHistoryViewProps } from "./billing-view-types";

/**
 * Bill history for Android: every invoice as one connected run, newest
 * first. A paid one opens to read or download; one that's due has Pay.
 */
export function BillingHistoryView({
  invoices,
  canPay,
  busy,
  onPayInvoice,
  onOpenInvoice,
  onBack,
  message,
  onDismissMessage,
  onRetry,
  refreshing,
  onRefresh,
  failed,
}: BillingHistoryViewProps) {
  return (
    <M3Screen
      title="Bill history"
      onBack={onBack}
      busy={!!busy}
      refreshing={refreshing}
      onRefresh={onRefresh}
      snackbar={{ message, actionLabel: "Retry", onAction: onRetry, onDismiss: onDismissMessage }}
    >
      {!invoices ? (
        failed ? (
          <M3Banner message={failed} onRetry={onRetry} />
        ) : (
          <M3Loading label="Loading bills" />
        )
      ) : invoices.length === 0 ? (
        <M3Empty title="No bills yet" body="Bills appear here once your plan is charged." icon={require("@/assets/icons/receipt_long.xml")} />
      ) : (
        invoices.map((inv, i) => {
          const line = invoiceLines(inv);
          const due = inv.status === "open";
          const n = invoices.length;
          return (
            <Card
              key={inv.id}
              group={n === 1 ? undefined : i === 0 ? "top" : i === n - 1 ? "bottom" : "middle"}
              onPress={!due && inv.url ? () => onOpenInvoice(inv) : undefined}
              spacing={10}
            >
              <CardRow>
                <IconBlob icon={require("@/assets/icons/receipt_long.xml")} shape="circle" emphasis={due} size={40} />
                <Grow>
                  <CardTitle>{line.title}</CardTitle>
                  <CardCaption>{line.caption}</CardCaption>
                </Grow>
                {!due && inv.url ? (
                  <Icon source={require("@/assets/icons/open_in_new.xml")} size={20} tint={palette.onSurfaceVariant} />
                ) : null}
              </CardRow>
              {due && inv.url ? (
                <M3Button
                  title={canPay ? "Pay" : "View"}
                  loading={busy === inv.id}
                  onPress={() => (canPay ? onPayInvoice(inv) : onOpenInvoice(inv))}
                />
              ) : null}
            </Card>
          );
        })
      )}
    </M3Screen>
  );
}
