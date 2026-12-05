import { M3Empty, M3Loading, M3Row, M3Screen } from "@/components/m3";
import type { MenusViewProps } from "./menus-view-types";

export function MenusView(props: MenusViewProps) {
  return (
    <M3Screen
      title="Menus"
      subtitle="Sold out and offers publish to the screens"
      onBack={props.onBack}
      refreshing={props.refreshing}
      onRefresh={props.onRefresh}
      snackbar={{ message: props.error, actionLabel: "Retry", onAction: props.onRetry, onDismiss: props.onDismissError }}
    >
      {props.loading ? <M3Loading label="Loading menus…" /> : props.menus.length === 0 ? (
        <M3Empty icon={require("@/assets/icons/widgets.xml")} title="No menus yet" body="Add products and a menu in the admin. They show up here." />
      ) : props.menus.map((menu, index) => (
        <M3Row
          key={menu.id}
          index={index}
          count={props.menus.length}
          title={menu.name}
          meta={menu.status === "published" ? "On screens" : "Draft"}
          leadingIcon={require("@/assets/icons/widgets.xml")}
          badge={{ label: menu.status === "published" ? "Published" : "Draft", tone: menu.status === "published" ? "positive" : "neutral" }}
          onPress={() => props.onOpen(menu.id)}
        />
      ))}
    </M3Screen>
  );
}
