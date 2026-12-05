import { usePaletteRevision } from "@/theme/palette-revision";
import { Linking } from "react-native";
import { useLocalSearchParams } from "expo-router";
import { M3Button, M3Empty, M3Screen } from "@/components/m3";

/**
 * This version of the app no longer works with the cloud (it is older than
 * GET /v1/meta's minimum). Nothing else is reachable until it is updated.
 */
export default function UpdateRequiredScreen() {
  usePaletteRevision();
  const { store } = useLocalSearchParams<{ store?: string }>();
  return (
    <M3Screen title="Update NEXIQ">
      <M3Empty
        icon={require("@/assets/icons/system_update.xml")}
        title="This version is out of date"
        body="Update NEXIQ to keep managing your screens. Your screens keep playing in the meantime."
      />
      {store ? <M3Button title="Update" onPress={() => void Linking.openURL(store)} /> : null}
    </M3Screen>
  );
}
