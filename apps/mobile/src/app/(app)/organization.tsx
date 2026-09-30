import { useRouter } from "expo-router";
import { OrgPicker } from "@/components/org-picker";

/** From More: switch to another organization. */
export default function SwitchOrganizationScreen() {
  const router = useRouter();
  return (
    <OrgPicker
      onBack={router.back}
      // Back to the tabs underneath, which remount for the new organization
      // (their layout is keyed by it). A replace stacked a second set.
      onChosen={() => router.dismissTo("/(app)/(tabs)/(fleet)")}
    />
  );
}
