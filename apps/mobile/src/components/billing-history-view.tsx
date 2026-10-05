import { M3Banner, M3Button, M3Empty, M3Loading, M3Row, M3Screen } from "@/components/m3";
import { invoiceLines } from "@/lib/billing";
import type { BillingHistoryViewProps } from "./billing-view-types";

/** Bill history from the kit, for the web build. */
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
        <M3Empty title="No bills yet" body="Bills appear here once your plan is charged." />
      ) : (
        invoices.map((inv, i) => {
          const line = invoiceLines(inv);
          return inv.status === "open" && canPay && inv.url ? (
            <M3Button key={inv.id} title={`Pay ${line.title}`} loading={busy === inv.id} onPress={() => onPayInvoice(inv)} />
          ) : (
            <M3Row
              key={inv.id}
              index={i}
              count={invoices.length}
              title={line.title}
              meta={line.caption}
              onPress={inv.url ? () => onOpenInvoice(inv) : undefined}
            />
          );
        })
      )}
    </M3Screen>
  );
}
