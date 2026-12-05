/** One of the two ways to add a screen. */
export interface SetupStep {
  href: string;
  title: string;
  meta: string;
}

export const SETUP_STEPS: SetupStep[] = [
  {
    href: "/(app)/add-screen",
    title: "Set up a screen",
    meta: "Pair with the display, then finish Wi-Fi and enrollment here. The setup network is also available.",
  },
  {
    href: "/(app)/(tabs)/setup/pair",
    title: "Add with code",
    meta: "For a screen that's already online: enter the code it shows.",
  },
];

/**
 * The Setup tab's first screen: the two ways to add a display. Each
 * platform draws it in its own idiom (`setup-hub-view.tsx`, and
 * `ios/setup-hub-view.tsx` on iOS).
 */
export interface SetupHubViewProps {
  onOpen: (href: string) => void;
}
