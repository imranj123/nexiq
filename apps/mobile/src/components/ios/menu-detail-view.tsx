import { Button, ContentUnavailableView, HStack, Picker, ProgressView, Spacer, Text, Toggle, VStack } from "@expo/ui/swift-ui";
import { accessibilityLabel, buttonStyle, disabled as disabledModifier, frame, labelsHidden, pickerStyle, tag } from "@expo/ui/swift-ui/modifiers";
import { haptic } from "@/lib/haptics";
import { Card, CardCaption, CardPage, CardTitle } from "./surfaces";
import { FILL } from "./shared";
import type { MenuDetailViewProps } from "../menu-detail-view-types";

export function MenuDetailView(props: MenuDetailViewProps) {
  return (
    <CardPage
      title={props.title}
      subtitle="Changes publish to screens showing this menu"
      refreshing={props.refreshing}
      onRefresh={props.onRefresh}
      snackbar={{ message: props.error, actionLabel: "Retry", onAction: props.onRetry, onDismiss: props.onDismissError }}
      search={{ placeholder: "Search items", onChangeText: props.onQuery }}
      sheet={props.sheet}
      dialog={props.dialog}
    >
      <Picker selection={props.status} onSelectionChange={(value) => { const next = String(value); if (next !== props.status) { haptic("selection"); props.onStatus(next); } }} modifiers={[pickerStyle("segmented"), frame({ maxWidth: FILL })]}>
        <Text modifiers={[tag("all")]}>All</Text>
        <Text modifiers={[tag("available")]}>Available</Text>
        <Text modifiers={[tag("sold")]}>Sold out</Text>
      </Picker>
      <Card onPress={props.onPickSection} spacing={0}>
        <HStack>
          <CardTitle>Section</CardTitle>
          <Spacer />
          <CardCaption>{props.sectionLabel}</CardCaption>
        </HStack>
      </Card>
      {props.loading ? (
        <VStack spacing={12} modifiers={[frame({ maxWidth: FILL })]}>
          <ProgressView />
          <CardCaption>Loading menu…</CardCaption>
        </VStack>
      ) : props.matches.length === 0 ? (
        <ContentUnavailableView title={props.total ? "No Matching Items" : "No Menu Items Yet"} systemImage="menucard" description={props.total ? "Try another search, section, or availability filter." : "Add products to this menu in the admin app."} />
      ) : (
        <Card spacing={14}>
          <CardCaption>{`${props.matches.length} of ${props.total}${props.busy ? " · Saving…" : ""}`}</CardCaption>
          {props.matches.map((row) => (
            <VStack key={row.key} alignment="leading" spacing={6}>
              <HStack spacing={12}>
                <VStack alignment="leading" spacing={2} modifiers={[frame({ maxWidth: FILL, alignment: "leading" })]}>
                  <CardTitle>{row.name}</CardTitle>
                  <CardCaption>{row.meta}</CardCaption>
                  {row.caption ? <CardCaption>{row.caption}</CardCaption> : null}
                </VStack>
                <Spacer />
                <Toggle isOn={row.soldOut} onIsOnChange={() => { if (!props.busy) props.onToggleSoldOut(row.item); }} modifiers={[disabledModifier(props.busy), labelsHidden(), accessibilityLabel(`Sold out, ${row.name}`)]} />
              </HStack>
              <Button label="Offer" onPress={props.busy ? undefined : () => props.onOffer(row.item)} modifiers={[disabledModifier(props.busy), buttonStyle("bordered"), frame({ minHeight: 44 })]} />
            </VStack>
          ))}
        </Card>
      )}
    </CardPage>
  );
}
