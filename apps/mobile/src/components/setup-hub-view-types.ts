/** One of the two steps of adding a screen. */
export interface SetupStep {
  href: string;
  title: string;
  meta: string;
}

export const SETUP_STEPS: SetupStep[] = [
  {
    href: "/(app)/add-screen",
    title: "Set up a screen",
    meta: "Join its setup network (NEXIQ-XXXX), choose your Wi-Fi, and it adds itself to your fleet.",
  },
  {
    href: "/(app)/(tabs)/setup/pair",
    title: "Pair with code",
    meta: "For a screen that's already online: enter the code it shows.",
  },
];

/**
 * The Setup tab's first screen: the two steps of adding a player. Each
 * platform draws it in its own idiom (`setup-hub-view.tsx`, and
 * `ios/setup-hub-view.tsx` on iOS).
 */
export interface SetupHubViewProps {
  onOpen: (href: string) => void;
}
