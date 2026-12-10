import { usePaletteRevision } from "@/theme/palette-revision";
import { useCallback, useState } from "react";
import { Linking } from "react-native";
import { useRouter } from "expo-router";
import * as ImagePicker from "expo-image-picker";
import { OnboardingView } from "@/components/onboarding-view";
import type { PermissionState } from "@/components/onboarding-view-types";
import { useAuth } from "@/lib/auth";

/** Lets the Fleet tab mount before the sheet is presented over it. */
const SHEET_AFTER_MS = 400;

export default function OnboardingScreen() {
  usePaletteRevision();
  const router = useRouter();
  const { markOnboarded } = useAuth();
  const [step, setStep] = useState(0);
  const [photos, setPhotos] = useState<PermissionState>("unknown");
  const [camera, setCamera] = useState<PermissionState>("unknown");
  const [asking, setAsking] = useState(false);

  // "Set up a screen" lands on Fleet with the Add Screen sheet over it, as
  // the + / Setup button opens it everywhere else, rather than on the old
  // Setup tab. The sheet is pushed once Fleet is in place beneath it.
  const finish = useCallback(
    async (destination: "setup" | "fleet") => {
      await markOnboarded();
      router.replace("/(app)/(tabs)/(fleet)");
      if (destination === "setup") {
        setTimeout(() => router.push("/(app)/add-screen"), SHEET_AFTER_MS);
      }
    },
    [markOnboarded, router],
  );

  const requestPermissions = useCallback(async () => {
    setAsking(true);
    try {
      const library = await ImagePicker.requestMediaLibraryPermissionsAsync();
      setPhotos(library.granted ? "granted" : "denied");
      const cam = await ImagePicker.requestCameraPermissionsAsync();
      setCamera(cam.granted ? "granted" : "denied");
    } finally {
      setAsking(false);
    }
  }, []);

  // Each platform draws its own; on iOS Metro resolves this to
  // `components/ios/onboarding-view.tsx`.
  return (
    <OnboardingView
      step={step}
      onStepChange={setStep}
      photos={photos}
      camera={camera}
      asking={asking}
      onRequestPermissions={() => void requestPermissions()}
      onOpenSettings={() => void Linking.openSettings()}
      onFinish={(destination) => void finish(destination)}
    />
  );
}
