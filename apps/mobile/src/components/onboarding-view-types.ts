export type PermissionState = "unknown" | "granted" | "denied";

/** The three steps, in order. */
export const ONBOARDING_STEPS = 3;

/**
 * The first-run flow's view: welcome, the two permissions, then how to add a
 * screen. The route owns the step and the permission requests; each platform
 * draws them in its own idiom (`onboarding-view.tsx`, and
 * `ios/onboarding-view.tsx` on iOS).
 */
export interface OnboardingViewProps {
  step: number;
  onStepChange: (step: number) => void;
  photos: PermissionState;
  camera: PermissionState;
  /** The system permission prompts are up. */
  asking: boolean;
  onRequestPermissions: () => void;
  /** Opens the app's page in Settings, to change a refused permission. */
  onOpenSettings: () => void;
  onFinish: (destination: "setup" | "fleet") => void;
}
