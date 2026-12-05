import { useSafeAreaInsets } from "react-native-safe-area-context";
import { View } from "react-native";
import { Stack } from "expo-router";
import {
  Button,
  Form,
  Host,
  HStack,
  Image,
  RoundedRectangle,
  Section,
  Spacer,
  Text,
  Toggle,
  VStack,
  ZStack,
} from "@expo/ui/swift-ui";
import {
  accessibilityLabel,
  buttonStyle,
  contentShape,
  shapes,
  font,
  foregroundStyle,
  frame,
  labelsHidden,
  listStyle,
  scrollContentBackground,
  tint,
} from "@expo/ui/swift-ui/modifiers";
import type { SFSymbol } from "sf-symbols-typescript";
import { usePalette } from "@/theme/use-palette";
import { OPERATOR_LINKS, type MoreViewProps } from "../more-view-types";
import { GlassToast } from "./shared";
import { ColorWash, glassListRow, useGroupedSurface } from "./surfaces";
import { ScrollEdgeLink } from "../../../modules/nexiq-scroll-edge";

const TOOLS: Record<string, { symbol: SFSymbol; color: string }> = {
  "/(app)/menus": { symbol: "menucard.fill", color: "#ff9500" },
  "/(app)/layouts": { symbol: "rectangle.split.2x1.fill", color: "#5856d6" },
  "/(app)/content": { symbol: "photo.on.rectangle.angled", color: "#32ade6" },
  "/(app)/playlists": { symbol: "list.and.film", color: "#ff2d55" },
  "/(app)/approvals": { symbol: "checkmark.seal.fill", color: "#34c759" },
  "/(app)/reports": { symbol: "chart.bar.fill", color: "#007aff" },
  "/(app)/organization": { symbol: "building.2.fill", color: "#af52de" },
};

const DESTRUCTIVE = "#ff3b30";

/** More: the person is the large title, colored tool rows, and ordinary destructive account rows. */
export function MoreView({ account, org, about, onDeleteAccount, appearance, onPickAppearance, nearby, billing, sheet, onOpen, signingOut, onSignOut, error, onRetry, onDismissError, refreshing, onRefresh }: MoreViewProps) {
  const palette = usePalette();
  const groupedSurface = useGroupedSurface();
  const insets = useSafeAreaInsets();
  const glass = glassListRow(groupedSurface);
  const name = account.name || account.email || "More";
  const detail = [account.name ? account.email : "", account.role ? roleLabel(account.role) : "", org.name !== "—" ? org.name : ""].filter(Boolean).join(" · ");

  return (
    <View style={{ flex: 1, backgroundColor: palette.background }}>
      <Stack.Screen options={{ title: name, headerLargeTitleEnabled: true }} />
      <ScrollEdgeLink subtitle={detail || undefined} refreshing={refreshing} onRefresh={onRefresh} />
      <Host style={{ position: "absolute", top: 0, right: 0, bottom: 0, left: 0 }} colorScheme={palette.scheme} pointerEvents="none">
        <ColorWash />
      </Host>
      <Host style={{ flex: 1 }} colorScheme={palette.scheme}>
        <Form modifiers={[tint(palette.primary), listStyle("insetGrouped"), scrollContentBackground("hidden")]}>
          <Section title="Tools">
            {OPERATOR_LINKS.map((link) => {
              const tool = TOOLS[link.href] ?? { symbol: "square.grid.2x2" as SFSymbol, color: "#8e8e93" };
              return (
                <Button key={link.href} onPress={() => onOpen(link.href)} modifiers={[buttonStyle("plain"), frame({ maxWidth: 100_000, minHeight: 44 }), ...glass]}>
                  <HStack spacing={12} modifiers={[frame({ maxWidth: 100_000, minHeight: 44 }), contentShape(shapes.rectangle())]}>
                    <Squircle symbol={tool.symbol} color={tool.color} />
                    <VStack alignment="leading" spacing={2}>
                      <Text>{link.title}</Text>
                      <Text modifiers={[font({ textStyle: "footnote" }), foregroundStyle(palette.onSurfaceVariant)]}>{link.meta}</Text>
                    </VStack>
                    <Spacer />
                    <Image systemName="chevron.right" modifiers={[font({ size: 13, weight: "semibold" }), foregroundStyle({ type: "hierarchical", style: "tertiary" })]} />
                  </HStack>
                </Button>
              );
            })}
          </Section>

          <Section title="Settings">
            <Button onPress={onPickAppearance} modifiers={[buttonStyle("plain"), frame({ maxWidth: 100_000, minHeight: 44 }), ...glass]}>
              <HStack spacing={12} modifiers={[frame({ maxWidth: 100_000, minHeight: 44 }), contentShape(shapes.rectangle())]}>
                <Squircle symbol="circle.lefthalf.filled" color="#8e8e93" />
                <Text>Appearance</Text>
                <Spacer />
                <Text modifiers={[foregroundStyle(palette.onSurfaceVariant)]}>{appearance}</Text>
                <Image systemName="chevron.up.chevron.down" modifiers={[font({ size: 12, weight: "semibold" }), foregroundStyle({ type: "hierarchical", style: "tertiary" })]} />
              </HStack>
            </Button>
            {nearby ? (
              <HStack spacing={12} modifiers={glass}>
                <Squircle symbol="iphone.radiowaves.left.and.right" color="#34c759" />
                <VStack alignment="leading" spacing={2}>
                  <Text>Screens Nearby</Text>
                  <Text modifiers={[font({ textStyle: "footnote" }), foregroundStyle(palette.onSurfaceVariant)]}>Notify me when a new screen is close by</Text>
                </VStack>
                <Spacer />
                <Toggle isOn={nearby.on} onIsOnChange={nearby.onChange} modifiers={[labelsHidden(), accessibilityLabel("Screens Nearby")]} />
              </HStack>
            ) : null}
          </Section>

          <Section title="Organization">
            <HStack spacing={12} modifiers={glass}>
              <Squircle symbol="building.2.fill" color="#af52de" />
              <VStack alignment="leading" spacing={2}>
                <Text>{org.name}</Text>
                <Text modifiers={[font({ textStyle: "footnote" }), foregroundStyle(palette.onSurfaceVariant)]}>
                  {org.workspaces.length === 1 ? "1 venue" : org.workspaces.length ? `${org.workspaces.length} venues` : "No venues yet"}
                </Text>
              </VStack>
            </HStack>
            {org.workspaces.map((ws) => (
              <HStack key={ws.id} spacing={12} modifiers={glass}>
                <Image systemName="mappin.circle.fill" modifiers={[foregroundStyle(palette.primary), frame({ width: 30 })]} />
                <Text>{ws.name}</Text>
                <Spacer />
              </HStack>
            ))}
          </Section>

          {billing ? (
            <Section title="Billing">
              <Button onPress={billing.onOpen} modifiers={[buttonStyle("plain"), frame({ maxWidth: 100_000, minHeight: 44 }), ...glass]}>
                <HStack spacing={12} modifiers={[frame({ maxWidth: 100_000, minHeight: 44 }), contentShape(shapes.rectangle())]}>
                  <Squircle symbol="creditcard.fill" color="#34c759" />
                  <VStack alignment="leading" spacing={2}>
                    <Text>Billing</Text>
                    <Text modifiers={[font({ textStyle: "footnote" }), foregroundStyle(palette.onSurfaceVariant)]}>{billing.caption}</Text>
                  </VStack>
                  <Spacer />
                  <Image systemName="chevron.right" modifiers={[font({ size: 13, weight: "semibold" }), foregroundStyle({ type: "hierarchical", style: "tertiary" })]} />
                </HStack>
              </Button>
            </Section>
          ) : null}

          <Section title="About">
            <HStack spacing={12} modifiers={glass}>
              <Squircle symbol="info.circle.fill" color="#007aff" />
              <VStack alignment="leading" spacing={2}>
                <Text>NEXIQ</Text>
                <Text modifiers={[font({ textStyle: "footnote" }), foregroundStyle(palette.onSurfaceVariant)]}>{about}</Text>
              </VStack>
            </HStack>
          </Section>

          <Section>
            <Button onPress={signingOut ? undefined : onSignOut} modifiers={[buttonStyle("plain"), frame({ maxWidth: 100_000, minHeight: 44 }), ...glass]}>
              <HStack modifiers={[frame({ maxWidth: 100_000, minHeight: 44 }), contentShape(shapes.rectangle())]}>
                <Text modifiers={[foregroundStyle(DESTRUCTIVE)]}>{signingOut ? "Signing Out…" : "Sign Out"}</Text>
                <Spacer />
              </HStack>
            </Button>
            <Button onPress={onDeleteAccount} modifiers={[buttonStyle("plain"), frame({ maxWidth: 100_000, minHeight: 44 }), ...glass]}>
              <HStack modifiers={[frame({ maxWidth: 100_000, minHeight: 44 }), contentShape(shapes.rectangle())]}>
                <Text modifiers={[foregroundStyle(DESTRUCTIVE)]}>Delete Account…</Text>
                <Spacer />
              </HStack>
            </Button>
          </Section>
        </Form>
      </Host>
      {sheet}
      <GlassToast request={{ message: error, actionLabel: "Retry", onAction: onRetry, onDismiss: onDismissError }} bottom={insets.bottom + 12} />
    </View>
  );
}

function Squircle({ symbol, color }: { symbol: SFSymbol; color: string }) {
  return (
    <ZStack modifiers={[frame({ width: 30, height: 30 })]}>
      <RoundedRectangle cornerRadius={7} modifiers={[foregroundStyle(color)]} />
      <Image systemName={symbol} modifiers={[font({ size: 15, weight: "semibold" }), foregroundStyle("#ffffff")]} />
    </ZStack>
  );
}

function roleLabel(role: string): string {
  const last = role.split("_").pop() ?? role;
  return last.charAt(0).toUpperCase() + last.slice(1);
}
