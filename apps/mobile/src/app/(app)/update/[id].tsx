import { usePaletteRevision } from "@/theme/palette-revision";
import { useLocalSearchParams, useRouter } from "expo-router";
import { SideloadView } from "@/components/sideload-view";
import { useSideload } from "@/lib/use-sideload";
import { canJoin } from "../../../../modules/nexiq-wifi";

/** Updating a screen that can't reach the cloud, carried from this phone. */
export default function SideloadScreen() {
  usePaletteRevision();
  const { id } = useLocalSearchParams<{ id: string }>();
  const router = useRouter();
  const s = useSideload(id ?? "");
  return (
    <SideloadView
      servicePIN={s.servicePIN}
      onServicePIN={s.setServicePIN}
      step={s.step}
      release={s.release}
      link={s.link}
      setLink={s.setLink}
      sent={s.sent}
      phase={s.phase}
      busy={s.busy}
      error={s.error}
      onClearError={s.clearError}
      onRetryFetch={() => void s.retryFetch()}
      onStart={() => void s.start()}
      onCancel={s.cancel}
      onBack={router.back}
      canJoin={canJoin}
    />
  );
}
