import { useCallback, useRef } from "react";
import { Stack } from "expo-router";
import { ContentUnavailableView, HStack, Image, Picker, ProgressView, Spacer, Text, VStack } from "@expo/ui/swift-ui";
import { font, foregroundStyle, frame, pickerStyle, tag } from "@expo/ui/swift-ui/modifiers";
import { M3ZonePreview } from "@/components/m3";
import { haptic } from "@/lib/haptics";
import type { LayoutsViewProps } from "../layouts-view-types";
import { Card, CardCaption, CardPage, CardTitle } from "./surfaces";
import { FILL } from "./shared";

export function LayoutsView(props: LayoutsViewProps) {
  // The embedded preview and its enclosing SwiftUI button can report one tap.
  const lastOpen = useRef(0);
  const { busy, onOpen } = props;
  const open = useCallback((layout: LayoutsViewProps["matches"][number]) => {
    const now = Date.now();
    if (busy || now - lastOpen.current < 600) return;
    lastOpen.current = now;
    onOpen(layout);
  }, [busy, onOpen]);
  return (
    <CardPage
      title="Layouts"
      subtitle="Choose a layout or start from a template"
      refreshing={props.refreshing}
      onRefresh={props.onRefresh}
      snackbar={{ message: props.error, actionLabel: "Retry", onAction: props.onRetry, onDismiss: props.onDismissError }}
      search={{ placeholder: "Search layouts", onChangeText: props.onQuery }}
      sheet={props.sheet}
      toolbar={
        <Stack.Toolbar placement="right">
          <Stack.Toolbar.Button icon="plus" accessibilityLabel="New layout" onPress={props.onNew} />
        </Stack.Toolbar>
      }
    >
      <Picker selection={props.tab} onSelectionChange={(value) => { const next = String(value); if (next !== props.tab) { haptic("selection"); props.onTab(next); } }} modifiers={[pickerStyle("segmented"), frame({ maxWidth: FILL })]}>
        <Text modifiers={[tag("mine")]}>{`Mine (${props.customCount})`}</Text>
        <Text modifiers={[tag("templates")]}>{`Templates (${props.templateCount})`}</Text>
      </Picker>
      {props.loading ? (
        <VStack spacing={12} modifiers={[frame({ maxWidth: FILL })]}>
          <ProgressView />
          <CardCaption>Loading layouts…</CardCaption>
        </VStack>
      ) : props.matches.length === 0 ? (
        <ContentUnavailableView title={props.query.trim() ? "No Matching Layouts" : props.isTemplate ? "No Templates" : "No Layouts Yet"} systemImage="rectangle.split.2x1" description={props.query.trim() ? "Try another name or template type." : "Use New layout to create a blank layout or start from a template."} />
      ) : props.matches.map((layout) => (
        <Card key={layout.id} onPress={() => open(layout)} spacing={10}>
          {(layout.zones || []).length ? <M3ZonePreview zones={layout.zones || []} height={100} onSelect={() => open(layout)} /> : null}
          <CardTitle>{layout.name}</CardTitle>
          <HStack spacing={6}>
            <Text modifiers={[font({ textStyle: "subheadline" }), foregroundStyle({ type: "hierarchical", style: "secondary" })]}>
              {`${(layout.zones || []).length} zones · ${layout.template}`}
            </Text>
            <Spacer />
            {props.isTemplate ? <Image systemName="plus.circle" modifiers={[font({ textStyle: "body" }), foregroundStyle({ type: "hierarchical", style: "tertiary" })]} /> : <Image systemName="chevron.right" modifiers={[font({ textStyle: "footnote", weight: "semibold" }), foregroundStyle({ type: "hierarchical", style: "tertiary" })]} />}
          </HStack>
        </Card>
      ))}
      {props.busy ? <ProgressView /> : null}
    </CardPage>
  );
}
