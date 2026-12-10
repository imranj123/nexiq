import { useState } from "react";
import { Box, DropdownMenu, DropdownMenuItem, Icon, Text } from "@expo/ui/jetpack-compose";
import { background, clickable, clip, Shapes, size } from "@expo/ui/jetpack-compose/modifiers";
import { typeScale } from "@/constants/m3";
import { useAuth } from "@/lib/auth";
import { usePalette } from "@/theme/use-palette";

/** Matches the app bar's 40dp icon buttons. */
const SIZE = 40;

/**
 * The venue's bubble at the leading edge of each tab's app bar, as iOS has it
 * (`ios/venue-button.tsx`): the venue's initial on the primary colour, in the
 * Expressive cookie shape the other avatars use. A tap opens a Material menu
 * with whose venue, organisation and account this is.
 *
 * A Compose node, so it goes in `M3Screen`'s `leading` slot.
 */
export function VenueButton() {
  const palette = usePalette();
  const { me, session } = useAuth();
  const [open, setOpen] = useState(false);
  const venue = me?.workspaces?.[0]?.name ?? me?.org?.name;
  if (!venue) return null;
  const org = me?.org?.name;
  const initial = (org || venue).trim().charAt(0).toUpperCase();
  const account = me?.email || session?.user.email;

  return (
    <DropdownMenu
      expanded={open}
      onDismissRequest={() => setOpen(false)}
      color={palette.surfaceContainerHigh}
    >
      <DropdownMenu.Trigger>
        <Box
          modifiers={[
            size(SIZE, SIZE),
            clip(Shapes.Material.Cookie9Sided),
            background(palette.primary),
            clickable(() => setOpen(true)),
          ]}
          contentAlignment="center"
        >
          <Text style={{ fontSize: 18, fontWeight: "700" }} color={palette.onPrimary}>
            {initial}
          </Text>
        </Box>
      </DropdownMenu.Trigger>
      <DropdownMenu.Items>
        <DropdownMenuItem enabled={false} elementColors={{ disabledTextColor: palette.onSurface, disabledLeadingIconColor: palette.primary }}>
          <DropdownMenuItem.LeadingIcon>
            <Icon source={require("@/assets/icons/location_on.xml")} size={20} />
          </DropdownMenuItem.LeadingIcon>
          <DropdownMenuItem.Text>
            <Text style={typeScale.titleMedium}>{venue}</Text>
          </DropdownMenuItem.Text>
        </DropdownMenuItem>
        {org && org !== venue ? (
          <DropdownMenuItem enabled={false} elementColors={{ disabledTextColor: palette.onSurfaceVariant, disabledLeadingIconColor: palette.onSurfaceVariant }}>
            <DropdownMenuItem.LeadingIcon>
              <Icon source={require("@/assets/icons/apartment.xml")} size={20} />
            </DropdownMenuItem.LeadingIcon>
            <DropdownMenuItem.Text>
              <Text style={typeScale.bodyMedium}>{org}</Text>
            </DropdownMenuItem.Text>
          </DropdownMenuItem>
        ) : null}
        {account ? (
          <DropdownMenuItem enabled={false} elementColors={{ disabledTextColor: palette.onSurfaceVariant, disabledLeadingIconColor: palette.onSurfaceVariant }}>
            <DropdownMenuItem.LeadingIcon>
              <Icon source={require("@/assets/icons/account_circle.xml")} size={20} />
            </DropdownMenuItem.LeadingIcon>
            <DropdownMenuItem.Text>
              <Text style={typeScale.bodyMedium}>{account}</Text>
            </DropdownMenuItem.Text>
          </DropdownMenuItem>
        ) : null}
      </DropdownMenu.Items>
    </DropdownMenu>
  );
}
