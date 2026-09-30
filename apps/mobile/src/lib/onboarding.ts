import * as SecureStore from "expo-secure-store";

const ONBOARDED_KEY = "nexiq_onboarded";

/**
 * Whether the operator has been through the welcome flow. Stored per install
 * rather than per session, so signing out does not replay onboarding.
 */
export async function hasCompletedOnboarding(): Promise<boolean> {
  try {
    return (await SecureStore.getItemAsync(ONBOARDED_KEY)) === "1";
  } catch {
    // A storage failure should never trap someone in onboarding.
    return true;
  }
}

export async function completeOnboarding(): Promise<void> {
  try {
    await SecureStore.setItemAsync(ONBOARDED_KEY, "1");
  } catch {
    // Non-fatal: the worst case is the flow shows again next launch.
  }
}
