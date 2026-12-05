import { Box, Column, Icon, Row, Switch, Text } from "@expo/ui/jetpack-compose";
import { background, clip, fillMaxWidth, padding, Shapes, size } from "@expo/ui/jetpack-compose/modifiers";
import { typeScale } from "@/constants/m3";
import { usePalette } from "@/theme/use-palette";
import { VenueButton } from "@/components/venue-button";
import { M3Button, M3Screen } from "@/components/m3";
import {
  Card,
  CardCaption,
  CardHeading,
  CardPair,
  CardRow,
  CardTitle,
  Gap,
  Grow,
  IconBlob,
  StatusPill,
  type BlobShape,
} from "@/components/m3/cards.android";
import { OPERATOR_LINKS, type MoreLink, type MoreViewProps } from "./more-view-types";

const TOOLS: Record<string, { icon: number; shape: BlobShape }> = {
  "/(app)/layouts": { icon: require("@/assets/icons/dashboard.xml"), shape: "cookie" },
  "/(app)/content": { icon: require("@/assets/icons/photo_library.xml"), shape: "clover" },
  "/(app)/playlists": { icon: require("@/assets/icons/playlist_play.xml"), shape: "burst" },
  "/(app)/approvals": { icon: require("@/assets/icons/verified.xml"), shape: "sunny" },
  "/(app)/reports": { icon: require("@/assets/icons/bar_chart.xml"), shape: "puffy" },
};

/**
 * More for Android, in the Fleet screen's card language drawn in Material 3
 * Expressive: who's signed in on the headline card, the operator tools as a
 * grid of cards in Expressive shapes, then settings, and sign-out last. iOS
 * draws the same layout in Liquid Glass (`ios/more-view.tsx`).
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
  const palette = usePalette();
  const initial = (account.name || account.email).trim().charAt(0).toUpperCase() || "N";
  const rows: MoreLink[][] = [];
  for (let i = 0; i < OPERATOR_LINKS.length; i += 2) rows.push(OPERATOR_LINKS.slice(i, i + 2));

  return (
    <M3Screen
      leading={<VenueButton />}
      title="More"
      subtitle={org.name !== "—" ? org.name : undefined}
      refreshing={refreshing}
      onRefresh={onRefresh}
      snackbar={{ message: error, actionLabel: "Retry", onAction: onRetry, onDismiss: onDismissError }}
      sheet={sheet}
    >
      <Card tone="hero">
        <CardRow>
          <Box
            modifiers={[size(56, 56), clip(Shapes.Material.Cookie9Sided), background(palette.primary)]}
            contentAlignment="center"
          >
            <Text style={{ fontSize: 24, fontWeight: "600" }} color={palette.onPrimary}>
              {initial}
            </Text>
          </Box>
          <Grow>
            <CardTitle tone="hero">{account.name || account.email}</CardTitle>
            {account.name ? (
              <CardCaption tone="hero" lines={1}>
                {account.email}
              </CardCaption>
            ) : null}
          </Grow>
          {account.role ? <StatusPill tone="hero" label={roleLabel(account.role)} /> : null}
        </CardRow>
      </Card>

      <CardHeading title="Tools" />
      {rows.map((row) => (
        <CardPair key={row.map((link) => link.href).join("+")}>
          {row.map((link) => {
            const tool = TOOLS[link.href];
            return (
              <Card key={link.href} half onPress={() => onOpen(link.href)} spacing={10}>
                <CardRow>
                  <IconBlob icon={tool?.icon ?? require("@/assets/icons/widgets.xml")} shape={tool?.shape ?? "cookie"} emphasis size={44} />
                  <Grow />
                  <Icon source={require("@/assets/icons/arrow_outward.xml")} size={20} tint={palette.onSurfaceVariant} />
                </CardRow>
                <Column verticalArrangement={{ spacedBy: 2 }}>
                  <CardTitle>{link.title}</CardTitle>
                  <CardCaption lines={2}>{link.meta}</CardCaption>
                </Column>
              </Card>
            );
          })}
        </CardPair>
      ))}

      <CardHeading title="Settings" />
      {/* One connected run: theme, nearby, the venue and what this is. */}
      <Card group="top" onPress={onPickAppearance}>
        <CardRow>
          <IconBlob icon={require("@/assets/icons/contrast.xml")} shape="circle" size={44} />
          <Grow>
            <CardTitle>Theme</CardTitle>
            <CardCaption>{appearance}</CardCaption>
          </Grow>
          <Icon source={require("@/assets/icons/expand_more.xml")} size={24} tint={palette.onSurfaceVariant} />
        </CardRow>
      </Card>
      {nearby ? (
        <>
          <Card group="middle" onPress={() => nearby.onChange(!nearby.on)}>
            <CardRow>
              <IconBlob icon={require("@/assets/icons/bluetooth_searching.xml")} shape="circle" size={44} />
              <Grow>
                <CardTitle>Screens nearby</CardTitle>
                <CardCaption>Notify me when a new screen is close by</CardCaption>
              </Grow>
              <Switch value={nearby.on} onCheckedChange={nearby.onChange} />
            </CardRow>
          </Card>
        </>
      ) : null}
      <Card group="middle" spacing={14}>
        <CardRow>
          <IconBlob icon={require("@/assets/icons/apartment.xml")} shape="circle" size={44} />
          <Grow>
            <CardTitle>{org.name}</CardTitle>
            <CardCaption>
              {org.workspaces.length === 1 ? "1 venue" : org.workspaces.length ? `${org.workspaces.length} venues` : "No venues yet"}
            </CardCaption>
          </Grow>
        </CardRow>
        {org.workspaces.map((ws) => (
          <Row
            key={ws.id}
            modifiers={[fillMaxWidth(), padding(12, 0, 0, 0)]}
            verticalAlignment="center"
            horizontalArrangement={{ spacedBy: 16 }}
          >
            <Icon source={require("@/assets/icons/location_on.xml")} size={22} tint={palette.primary} />
            <Text style={typeScale.bodyLarge} color={palette.onSurface}>
              {ws.name}
            </Text>
          </Row>
        ))}
      </Card>
      {billing ? (
        <Card group="middle" onPress={billing.onOpen}>
          <CardRow>
            <IconBlob icon={require("@/assets/icons/credit_card.xml")} shape="circle" size={44} />
            <Grow>
              <CardTitle>Billing</CardTitle>
              <CardCaption lines={1}>{billing.caption}</CardCaption>
            </Grow>
            <Icon source={require("@/assets/icons/arrow_outward.xml")} size={20} tint={palette.onSurfaceVariant} />
          </CardRow>
        </Card>
      ) : null}
      <Card group="bottom">
        <CardRow>
          <IconBlob icon={require("@/assets/icons/info.xml")} shape="circle" size={44} />
          <Grow>
            <CardTitle>NEXIQ</CardTitle>
            <CardCaption lines={2}>{about}</CardCaption>
          </Grow>
        </CardRow>
      </Card>

      <Gap size={20} />
      <M3Button title="Sign out" variant="outlined" onPress={onSignOut} loading={signingOut} />
      <Gap size={8} />
      <Card onPress={onDeleteAccount}>
        <CardRow>
          <IconBlob icon={require("@/assets/icons/no_accounts.xml")} shape="circle" size={44} />
          <Grow>
            <CardTitle>Delete account</CardTitle>
            <CardCaption>Remove your account and its sign-in for good</CardCaption>
          </Grow>
        </CardRow>
      </Card>
    </M3Screen>
  );
}

/** "org_owner" → "Owner". */
function roleLabel(role: string): string {
  const last = role.split("_").pop() ?? role;
  return last.charAt(0).toUpperCase() + last.slice(1);
}
