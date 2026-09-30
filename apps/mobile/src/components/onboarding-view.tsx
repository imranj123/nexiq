import { useEffect } from "react";
import { BackHandler } from "react-native";
import {
  M3Button,
  M3Glow,
  M3HeroCarousel,
  M3Row,
  M3Screen,
  M3Section,
  M3Steps,
  type M3HeroSlide,
} from "@/components/m3";
import type { OnboardingViewProps, PermissionState } from "./onboarding-view-types";

/**
 * Each step gets its own expressive shape. The carousel stays mounted across
 * steps so the shape can spin from one to the next instead of cutting.
 */
const HERO_SLIDES: M3HeroSlide[] = [
  // The welcome page leads with the logo itself; the next pages take icons.
  { logo: true, shape: "cookie" },
  { icon: require("@/assets/icons/encrypted.xml"), shape: "clover" },
  { icon: require("@/assets/icons/cast.xml"), shape: "burst" },
];

const COPY = [
  {
    title: "Run your screens from here",
    subtitle: "Every display in your venue on one list.",
  },
  {
    title: "Two permissions",
    subtitle: "Used only when you choose to put something on a screen.",
  },
  {
    title: "Add your first screen",
    subtitle: "Three steps, once per player.",
  },
];

/** What the operator actually gets, named after the tabs they will land in. */
const WELCOME_POINTS = [
  {
    title: "See every screen",
    meta: "Which displays are online, and what each one is playing",
  },
  {
    title: "Publish from your phone",
    meta: "Send images, video, and playlists to any screen",
  },
  {
    title: "Check before it goes live",
    meta: "Review and approve publish requests from your team",
  },
];

const PAIRING_STEPS = [
  {
    title: "Power on the player",
    meta: "It shows a pairing code and starts a NEXIQ-XXXX network",
  },
  {
    title: "Join it to your Wi-Fi",
    meta: "Connect your phone to that network, then pick your site Wi-Fi",
  },
  {
    title: "Enter the pairing code",
    meta: "The screen joins your fleet and starts playing",
  },
];

function describe(state: PermissionState): string {
  if (state === "granted") return "Allowed";
  if (state === "denied") return "Not allowed — change this in Settings";
  return "Not requested yet";
}

/**
 * First run for Android (and web): the Expressive hero shape morphing between
 * steps over the Material glow. iOS draws its own, in
 * `ios/onboarding-view.tsx`.
 */
/** Android's Back steps back through the pages, as the app bar's arrow does. */
function useStepBack(step: number, onStepChange: (step: number) => void) {
  useEffect(() => {
    const subscription = BackHandler.addEventListener("hardwareBackPress", () => {
      if (step === 0) return false;
      onStepChange(step - 1);
      return true;
    });
    return () => subscription.remove();
  }, [step, onStepChange]);
}

export function OnboardingView({
  step,
  onStepChange,
  photos,
  camera,
  asking,
  onRequestPermissions,
  onFinish,
}: OnboardingViewProps) {
  const answered = photos !== "unknown";
  useStepBack(step, onStepChange);

  function body() {
    if (step === 0) {
      return (
        <>
          <M3Section label="What you can do" />
          {WELCOME_POINTS.map((point, index) => (
            <M3Row
              key={point.title}
              index={index}
              count={WELCOME_POINTS.length}
              title={point.title}
              meta={point.meta}
            />
          ))}
        </>
      );
    }

    if (step === 1) {
      return (
        <>
          <M3Section label="What they are for" />
          <M3Row
            index={0}
            count={2}
            title="Photos and video"
            meta="Pick existing artwork to publish to a screen"
            caption={describe(photos)}
            badge={photos === "granted" ? { label: "Allowed", tone: "positive" } : undefined}
          />
          <M3Row
            index={1}
            count={2}
            title="Camera"
            meta="Capture a photo on the spot for a screen"
            caption={describe(camera)}
            badge={camera === "granted" ? { label: "Allowed", tone: "positive" } : undefined}
          />
        </>
      );
    }

    return (
      <>
        {PAIRING_STEPS.map((item, index) => (
          <M3Row
            key={item.title}
            index={index}
            count={PAIRING_STEPS.length}
            title={item.title}
            meta={item.meta}
          />
        ))}
      </>
    );
  }

  function footer() {
    if (step === 0) {
      return (
        <>
          <M3Button title="Get started" onPress={() => onStepChange(1)} />
          <M3Button title="Skip setup" variant="outlined" onPress={() => onFinish("fleet")} />
        </>
      );
    }

    if (step === 1) {
      return (
        <>
          {answered ? (
            <M3Button title="Continue" onPress={() => onStepChange(2)} />
          ) : (
            <M3Button title="Allow access" onPress={onRequestPermissions} loading={asking} />
          )}
          <M3Button
            title={answered ? "Back" : "Not now"}
            variant="outlined"
            onPress={() => onStepChange(answered ? 0 : 2)}
          />
        </>
      );
    }

    return (
      <>
        <M3Button title="Set up a screen" onPress={() => onFinish("setup")} />
        <M3Button title="I will do this later" variant="outlined" onPress={() => onFinish("fleet")} />
      </>
    );
  }

  return (
    <M3Screen
      backdrop={<M3Glow />}
      title={COPY[step].title}
      subtitle={COPY[step].subtitle}
      onBack={step > 0 ? () => onStepChange(step - 1) : undefined}
      header={
        <>
          <M3HeroCarousel slides={HERO_SLIDES} current={step} size={148} />
          <M3Steps count={HERO_SLIDES.length} current={step} />
        </>
      }
      footer={footer()}
    >
      {body()}
    </M3Screen>
  );
}
