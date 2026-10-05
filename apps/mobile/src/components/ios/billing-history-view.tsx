import { Button, ContentUnavailableView, Image, Text, VStack } from "@expo/ui/swift-ui";
import { buttonStyle, controlSize, font, foregroundStyle, frame } from "@expo/ui/swift-ui/modifiers";
import { M3Skeleton } from "@/components/m3";
import { invoiceLines } from "@/lib/billing";
import type { BillingHistoryViewProps } from "../billing-view-types";
import { Card, CardCaption, CardPage, CardRow, CardTitle, IconBubble, Spacer } from "./surfaces";
import { ButtonSpinner, FILL } from "./shared";

/** Bill history for iOS: every bill, newest first, to read or pay. */
export function BillingHistoryView({
  invoices,
  canPay,
  busy,
  onPayInvoice,
  onOpenInvoice,
  message,
  onDismissMessage,
  onRetry,
  refreshing,
  onRefresh,
  failed,
}: BillingHistoryViewProps) {
  if (!invoices) {
    return (
      <CardPage title="Bill History">
        {failed ? (
          <>
            <ContentUnavailableView title="Can’t Load Bills" systemImage="doc.text.magnifyingglass" description={failed} />
            <Button label="Try Again" onPress={onRetry} modifiers={[buttonStyle("glass"), controlSize("large"), frame({ maxWidth: FILL })]} />
          </>
        ) : (
          <M3Skeleton variant="cards" />
        )}
      </CardPage>
    );
  }
  return (
    <CardPage
      title="Bill History"
      refreshing={refreshing}
      onRefresh={onRefresh}
      snackbar={{ message, actionLabel: "Retry", onAction: onRetry, onDismiss: onDismissMessage }}
    >
      {invoices.length === 0 ? (
        <ContentUnavailableView title="No Bills Yet" systemImage="doc.text" description="Bills appear here once your plan is charged." />
      ) : (
        <Card>
          {invoices.map((inv) => {
            const line = invoiceLines(inv);
            const due = inv.status === "open";
            return (
              <VStack key={inv.id} alignment="leading" spacing={8}>
                <Button onPress={inv.url && !due ? () => onOpenInvoice(inv) : undefined} modifiers={[buttonStyle("plain")]}>
                  <CardRow>
                    <IconBubble systemName="doc.text" emphasis={due} size={36} />
                    <VStack alignment="leading" spacing={2}>
                      <CardTitle>{line.title}</CardTitle>
                      <CardCaption>{line.caption}</CardCaption>
                    </VStack>
                    <Spacer />
                    {inv.url && !due ? (
                      <Image
                        systemName="arrow.up.right"
                        modifiers={[font({ textStyle: "footnote", weight: "semibold" }), foregroundStyle({ type: "hierarchical", style: "tertiary" })]}
                      />
                    ) : null}
                  </CardRow>
                </Button>
                {due && inv.url ? (
                  <Button
                    onPress={() => (canPay ? onPayInvoice(inv) : onOpenInvoice(inv))}
                    modifiers={[buttonStyle("glassProminent"), controlSize("large"), frame({ maxWidth: FILL })]}
                  >
                    {busy === inv.id ? (
                      <ButtonSpinner />
                    ) : (
                      <Text modifiers={[font({ weight: "semibold" }), frame({ maxWidth: FILL })]}>{canPay ? "Pay" : "View"}</Text>
                    )}
                  </Button>
                ) : null}
              </VStack>
            );
          })}
        </Card>
      )}
    </CardPage>
  );
}
