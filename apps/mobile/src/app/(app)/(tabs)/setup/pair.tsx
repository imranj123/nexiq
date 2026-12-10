import { usePaletteRevision } from "@/theme/palette-revision";
import { useCallback, useState } from "react";
import { useRouter } from "expo-router";
import { PAIRING_CODE_LENGTH, claimDevice } from "@/lib/api";
import { M3Button, M3Dialog, M3Screen, M3Section } from "@/components/m3";
import { M3CodeField, M3Field } from "@/components/m3/fields";

export default function PairScreen() {
  usePaletteRevision();
  const router = useRouter();
  const [code, setCode] = useState("");
  const [name, setName] = useState("");
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState("");
  const [paired, setPaired] = useState<{ id: string; label: string } | null>(null);

  const handlePair = useCallback(async () => {
    if (!code.trim()) return;
    setLoading(true);
    setError("");
    try {
      const { device } = await claimDevice(code.trim(), name.trim() || undefined);
      setCode("");
      setName("");
      setPaired({ id: device.id, label: device.name || device.id });
    } catch (err) {
      setError(err instanceof Error ? err.message : "Pairing failed");
    } finally {
      setLoading(false);
    }
  }, [code, name, router]);

  return (
    <M3Screen
      snackbar={{
        message: error,
        onDismiss: () => setError(""),
      }}
      title="Pair a screen"
      subtitle="Enter the code the player shows once it is online, such as 7KQ4-M2XP."
      onBack={router.back}
      dialog={
        <M3Dialog
          visible={!!paired}
          title="Screen paired"
          message={paired ? `${paired.label} is now in your fleet.` : undefined}
          confirmLabel="View screen"
          dismissLabel="Done"
          onConfirm={() => {
            const target = paired;
            setPaired(null);
            if (target) {
              router.push({ pathname: "/(app)/device/[id]", params: { id: target.id } });
            }
          }}
          onDismiss={() => {
            setPaired(null);
            router.push("/(app)/(tabs)/(fleet)");
          }}
        />
      }
    >

      <M3Section label="Pairing code" />
      <M3CodeField
        length={PAIRING_CODE_LENGTH}
        onChangeText={setCode}
        onComplete={handlePair}
      />

      <M3Section label="Name this screen" />
      <M3Field
        label="Name (optional)"
        onChangeText={setName}
        onSubmit={handlePair}
      />

      <M3Button
        title="Pair screen"
        onPress={handlePair}
        loading={loading}
        disabled={code.trim().length < PAIRING_CODE_LENGTH}
      />
    </M3Screen>
  );
}
