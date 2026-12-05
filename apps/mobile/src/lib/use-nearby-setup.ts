import { useCallback } from "react";
import { AppState } from "react-native";
import { useFocusEffect, useRouter } from "expo-router";
import { useAuth } from "./auth";
import { canNotifyNearby } from "./nearby";
import { hasBluetoothPermission } from "./ble/permissions";
import { radioState, scanForScreens } from "./ble/radio";
import { NearbyProximity } from "./nearby-proximity";

const proximity = new NearbyProximity();

/** Only mounted on landing pages; never interrupts an editor or another app. */
export function useNearbySetup() {
  const { me, stage, onboarded } = useAuth();
  const router = useRouter();
  const allowed =
    stage === "signed-in" && onboarded && canNotifyNearby(me?.role);
  useFocusEffect(
    useCallback(() => {
      if (!allowed) return;
      let disposed = false;
      let generation = 0;
      let checking = false;
      let presented = false;
      let stop: (() => void) | undefined;
      const pause = () => {
        generation++;
        stop?.();
        stop = undefined;
        proximity.reset();
      };
      const begin = async () => {
        if (
          disposed ||
          presented ||
          checking ||
          stop ||
          AppState.currentState !== "active"
        )
          return;
        const current = generation;
        checking = true;
        try {
          // Automatic discovery never requests permission over an unrelated page.
          if (!(await hasBluetoothPermission()) || radioState() !== "poweredOn")
            return;
          if (
            disposed ||
            current !== generation ||
            AppState.currentState !== "active"
          )
            return;
          stop = scanForScreens((device) => {
            if (
              disposed ||
              presented ||
              AppState.currentState !== "active" ||
              !proximity.observe(device, Date.now())
            )
              return;
            presented = true;
            pause();
            router.push({
              pathname: "/(app)/add-screen",
              params: { ble: device.id },
            });
          }, pause);
        } catch {
          pause();
        } finally {
          checking = false;
        }
      };
      void begin();
      const app = AppState.addEventListener("change", (state) => {
        if (state === "active") void begin();
        else pause();
      });
      // Bluetooth can be enabled from Quick Settings without a route change.
      const retry = setInterval(() => {
        if (stop && radioState() !== "poweredOn") pause();
        void begin();
      }, 15_000);
      return () => {
        disposed = true;
        pause();
        clearInterval(retry);
        app.remove();
      };
    }, [allowed, router]),
  );
}
