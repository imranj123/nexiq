import { useLocalSearchParams, useRouter } from "expo-router";
import { OwnedNetworkView } from "@/components/owned-network-view";
import { useAuth } from "@/lib/auth";
import { useOwnedNetwork } from "@/lib/use-owned-network";
import { usePaletteRevision } from "@/theme/palette-revision";

export default function DeviceNetworkScreen() {
  usePaletteRevision();
  const { id } = useLocalSearchParams<{ id: string }>();
  const { me } = useAuth();
  const allowed = me?.role === "owner" || me?.role === "admin";
  const router = useRouter();
  const network = useOwnedNetwork(id, allowed);
  return (
    <OwnedNetworkView {...network} allowed={allowed} onBack={router.back} />
  );
}
