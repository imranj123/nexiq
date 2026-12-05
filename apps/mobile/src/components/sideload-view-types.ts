import type { OSRelease } from "@/lib/api";
import type { SetupLink } from "@/lib/use-pairing";
import type { SideloadStep } from "@/lib/use-sideload";

export interface SideloadViewProps {
  servicePIN: string;
  onServicePIN: (pin: string) => void;
  step: SideloadStep;
  release: OSRelease | null;
  link: SetupLink;
  setLink: (patch: Partial<SetupLink>) => void;
  sent: number;
  phase: string;
  busy: boolean;
  error: string;
  onClearError: () => void;
  onRetryFetch: () => void;
  onStart: () => void;
  onCancel: () => void;
  onBack: () => void;
  canJoin: boolean;
}
