import { M3Row, M3Screen } from "@/components/m3";
import { SETUP_STEPS, type SetupHubViewProps } from "./setup-hub-view-types";

/**
 * The Setup hub for Android (and web): the two steps as Material rows. iOS
 * draws its own, in `ios/setup-hub-view.tsx`.
 */
export function SetupHubView({ onOpen }: SetupHubViewProps) {
  return (
    <M3Screen
      title="Add a screen"
      subtitle="Provision Wi-Fi over SoftAP, then pair it with the code on the screen."
    >
      {SETUP_STEPS.map((step, index) => (
        <M3Row
          key={step.href}
          index={index}
          count={SETUP_STEPS.length}
          title={step.title}
          meta={step.meta}
          onPress={() => onOpen(step.href)}
        />
      ))}
    </M3Screen>
  );
}
