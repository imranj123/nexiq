import { Fragment } from "react";
import { Button, Circle, Divider, HStack, Image, Text, Toggle, VStack, ZStack } from "@expo/ui/swift-ui";
import {
  buttonStyle,
  controlSize,
  font,
  foregroundStyle,
  frame,
  labelsHidden,
  lineLimit,
  padding,
} from "@expo/ui/swift-ui/modifiers";
import type { SFSymbol } from "sf-symbols-typescript";
import { palette } from "@/theme/material";
import { OPERATOR_LINKS, type MoreLink, type MoreViewProps } from "../more-view-types";
import {
  Card,
  CardCaption,
  CardHeading,
  CardPage,
  CardPair,
  CardRow,
  CardTitle,
  IconBubble,
  Spacer,
  StatusPill,
  headlineTint,
} from "./surfaces";
import { ButtonSpinner, FILL } from "./shared";

const SYMBOLS: Record<string, SFSymbol> = {
  "/(app)/layouts": "rectangle.split.2x1.fill",
  "/(app)/content": "photo.on.rectangle.angled",
  "/(app)/playlists": "list.and.film",
  "/(app)/approvals": "checkmark.seal.fill",
  "/(app)/reports": "chart.bar.fill",
};

/**
 * More for iOS, in the Fleet screen's language: Liquid Glass cards over the
 * page glow. Who's signed in comes first, then the operator tools as a grid,
 * then settings, and sign-out last, set apart.
 */
export function MoreView({
  account,
  org,
  about,
  onDeleteAccount,
  appearance,
  onPickAppearance,
  nearby,
  billing,
  sheet,
  onOpen,
  signingOut,
  onSignOut,
  error,
  onRetry,
  onDismissError,
  refreshing,
  onRefresh,
}: MoreViewProps) {
  const initial = (account.name || account.email).trim().charAt(0).toUpperCase() || "N";
  const rows: MoreLink[][] = [];
  for (let i = 0; i < OPERATOR_LINKS.length; i += 2) rows.push(OPERATOR_LINKS.slice(i, i + 2));

  return (
    <CardPage
      glow
      title="More"
      subtitle={org.name !== "—" ? org.name : undefined}
      refreshing={refreshing}
      onRefresh={onRefresh}
      snackbar={{ message: error, actionLabel: "Retry", onAction: onRetry, onDismiss: onDismissError }}
      sheet={sheet}
    >
      <Card tone="glass" glassTint={headlineTint()} spacing={0}>
        <CardRow>
          <ZStack modifiers={[frame({ width: 52, height: 52 })]}>
            <Circle modifiers={[foregroundStyle(palette.primary)]} />
            <Text modifiers={[font({ size: 22, weight: "semibold", design: "rounded" }), foregroundStyle(palette.onPrimary)]}>
              {initial}
            </Text>
          </ZStack>
          <VStack alignment="leading" spacing={2}>
            <Text modifiers={[font({ textStyle: "headline" }), lineLimit(1)]}>{account.name || account.email}</Text>
            {account.name ? <CardCaption>{account.email}</CardCaption> : null}
          </VStack>
          <Spacer />
          {account.role ? <StatusPill label={roleLabel(account.role)} /> : null}
        </CardRow>
      </Card>

      <CardHeading title="Tools" />
      {rows.map((row) => (
        <CardPair key={row.map((link) => link.href).join("+")}>
          {row.map((link) => (
            <Card key={link.href} tone="glass" onPress={() => onOpen(link.href)} spacing={8}>
              <CardRow>
                <IconBubble systemName={SYMBOLS[link.href] ?? "square.grid.2x2"} emphasis size={40} />
                <Spacer />
                <Image
                  systemName="arrow.up.right"
                  modifiers={[font({ textStyle: "footnote", weight: "semibold" }), foregroundStyle({ type: "hierarchical", style: "tertiary" })]}
                />
              </CardRow>
              <VStack alignment="leading" spacing={2} modifiers={[padding({ top: 6 })]}>
                <CardTitle>{link.title}</CardTitle>
                <CardCaption>{link.meta}</CardCaption>
              </VStack>
            </Card>
          ))}
        </CardPair>
      ))}

      <CardHeading title="Settings" />
      <Card tone="glass" onPress={onPickAppearance}>
        <CardRow>
          <IconBubble systemName="circle.lefthalf.filled" size={40} />
          <VStack alignment="leading" spacing={2}>
            <CardTitle>Theme</CardTitle>
            <CardCaption>{appearance}</CardCaption>
          </VStack>
          <Spacer />
          <Image
            systemName="chevron.up.chevron.down"
            modifiers={[font({ textStyle: "footnote", weight: "semibold" }), foregroundStyle({ type: "hierarchical", style: "tertiary" })]}
          />
        </CardRow>
      </Card>

      {nearby ? (
        <Card tone="glass">
          <CardRow>
            <IconBubble systemName="iphone.radiowaves.left.and.right" size={40} />
            <VStack alignment="leading" spacing={2}>
              <CardTitle>Screens Nearby</CardTitle>
              <CardCaption>Notify me when a new screen is close by</CardCaption>
            </VStack>
            <Spacer />
            <Toggle isOn={nearby.on} onIsOnChange={nearby.onChange} modifiers={[labelsHidden()]} />
          </CardRow>
        </Card>
      ) : null}

      <Card tone="glass" spacing={0}>
        <CardRow>
          <IconBubble systemName="building.2.fill" size={40} />
          <VStack alignment="leading" spacing={2}>
            <CardTitle>{org.name}</CardTitle>
            <CardCaption>
              {org.workspaces.length === 1 ? "1 venue" : org.workspaces.length ? `${org.workspaces.length} venues` : "No venues yet"}
            </CardCaption>
          </VStack>
          <Spacer />
        </CardRow>
        {org.workspaces.map((ws) => (
          <Fragment key={ws.id}>
            <Divider modifiers={[padding({ vertical: 12 })]} />
            <HStack spacing={12} modifiers={[frame({ maxWidth: FILL, alignment: "leading" })]}>
              <Image
                systemName="mappin.circle.fill"
                modifiers={[font({ size: 20 }), foregroundStyle(palette.primary), frame({ width: 40 })]}
              />
              <Text modifiers={[font({ textStyle: "subheadline" }), lineLimit(1)]}>{ws.name}</Text>
              <Spacer />
            </HStack>
          </Fragment>
        ))}
      </Card>

      {billing ? (
        <Card tone="glass" onPress={billing.onOpen}>
          <CardRow>
            <IconBubble systemName="creditcard.fill" size={40} />
            <VStack alignment="leading" spacing={2}>
              <CardTitle>Billing</CardTitle>
              <CardCaption>{billing.caption}</CardCaption>
            </VStack>
            <Spacer />
            <Image
              systemName="chevron.right"
              modifiers={[font({ textStyle: "footnote", weight: "semibold" }), foregroundStyle({ type: "hierarchical", style: "tertiary" })]}
            />
          </CardRow>
        </Card>
      ) : null}

      <Card tone="glass">
        <CardRow>
          <IconBubble systemName="info.circle.fill" size={40} />
          <VStack alignment="leading" spacing={2}>
            <CardTitle>NEXIQ</CardTitle>
            <CardCaption>{about}</CardCaption>
          </VStack>
          <Spacer />
        </CardRow>
      </Card>

      <Button
        role="destructive"
        onPress={onSignOut}
        modifiers={[buttonStyle("glass"), controlSize("large"), frame({ maxWidth: FILL }), padding({ top: 10 })]}
      >
        {signingOut ? (
          <ButtonSpinner prominent={false} />
        ) : (
          <Text modifiers={[font({ weight: "semibold" }), frame({ maxWidth: FILL })]}>Sign Out</Text>
        )}
      </Button>

      <Button
        role="destructive"
        onPress={onDeleteAccount}
        modifiers={[buttonStyle("borderless"), controlSize("regular"), frame({ maxWidth: FILL })]}
      >
        <Text modifiers={[font({ textStyle: "subheadline" }), frame({ maxWidth: FILL })]}>Delete Account…</Text>
      </Button>
    </CardPage>
  );
}

/** "org_owner" → "Owner". */
function roleLabel(role: string): string {
  const last = role.split("_").pop() ?? role;
  return last.charAt(0).toUpperCase() + last.slice(1);
}
