import { Button, Circle, Host, Menu, Section, Text, ZStack } from "@expo/ui/swift-ui";
import { disabled, font, foregroundStyle, frame } from "@expo/ui/swift-ui/modifiers";
import { useAuth } from "@/lib/auth";
import { resolvedScheme } from "@/theme/appearance";
import { palette } from "@/theme/material";

/** Matches the diameter of the Liquid Glass bar buttons beside it. */
const SIZE = 44;

/**
 * The venue's bubble, at the leading edge of every tab's navigation bar: the
 * venue's initial on the accent, filling the bubble the way an account avatar
 * does, and a native menu with whose venue and organisation this is.
 *
 * It sits in the bar as a custom item with the shared glass background hidden,
 * so the orange circle *is* the bubble rather than a glyph inside one.
 */
export function VenueButton() {
  const { me, session } = useAuth();
  const venue = me?.workspaces?.[0]?.name ?? me?.org?.name;
  if (!venue) return null;
  const org = me?.org?.name;
  const initial = (org || venue).trim().charAt(0).toUpperCase();
  const account = me?.email || session?.user.email;

  return (
    <Host matchContents colorScheme={resolvedScheme()}>
      <Menu
        label={
          <ZStack modifiers={[frame({ width: SIZE, height: SIZE })]}>
            <Circle modifiers={[foregroundStyle(palette.primary)]} />
            <Text
              modifiers={[font({ size: SIZE * 0.46, weight: "bold", design: "rounded" }), foregroundStyle(palette.onPrimary)]}
            >
              {initial}
            </Text>
          </ZStack>
        }
      >
        <Section title={venue}>
          {org && org !== venue ? (
            <Button label={org} systemImage="building.2" modifiers={[disabled(true)]} />
          ) : null}
          {account ? <Button label={account} systemImage="person.crop.circle" modifiers={[disabled(true)]} /> : null}
        </Section>
      </Menu>
    </Host>
  );
}
