import { ContentUnavailableView, HStack, Image, ProgressView, Spacer, VStack } from "@expo/ui/swift-ui";
import { font, foregroundStyle, frame } from "@expo/ui/swift-ui/modifiers";
import { Card, CardCaption, CardPage, CardTitle, IconBubble } from "./surfaces";
import { FILL } from "./shared";
import type { MenusViewProps } from "../menus-view-types";

export function MenusView(props: MenusViewProps) {
  return (
    <CardPage
      title="Menus"
      subtitle="Sold out and offers publish to the screens"
      refreshing={props.refreshing}
      onRefresh={props.onRefresh}
      snackbar={{ message: props.error, actionLabel: "Retry", onAction: props.onRetry, onDismiss: props.onDismissError }}
    >
      {props.loading ? (
        <VStack spacing={12} modifiers={[frame({ maxWidth: FILL })]}>
          <ProgressView />
          <CardCaption>Loading menus…</CardCaption>
        </VStack>
      ) : props.menus.length === 0 ? (
        <ContentUnavailableView title="No Menus Yet" systemImage="menucard" description="Add products and a menu in the admin. They show up here." />
      ) : props.menus.map((menu) => (
        <Card key={menu.id} onPress={() => props.onOpen(menu.id)}>
          <HStack spacing={12}>
            <IconBubble systemName="menucard.fill" emphasis size={44} />
            <VStack alignment="leading" spacing={2} modifiers={[frame({ maxWidth: FILL, alignment: "leading" })]}>
              <CardTitle>{menu.name}</CardTitle>
              <CardCaption>{menu.status === "published" ? "Published · on screens" : "Draft"}</CardCaption>
            </VStack>
            <Spacer />
            <Image systemName="chevron.right" modifiers={[font({ textStyle: "footnote", weight: "semibold" }), foregroundStyle({ type: "hierarchical", style: "tertiary" })]} />
          </HStack>
        </Card>
      ))}
    </CardPage>
  );
}
