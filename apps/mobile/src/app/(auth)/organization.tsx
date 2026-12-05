import { usePaletteRevision } from "@/theme/palette-revision";
import { OrgPicker } from "@/components/org-picker";

/** After signing in: an account picks the organization to open. */
export default function ChooseOrganizationScreen() {
  usePaletteRevision();
  return <OrgPicker autoOpenSingle />;
}
