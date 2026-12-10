import { createManagementGrant } from "@/lib/api";
import type { ScreenInfo, Session } from "./session";

/** Call only after the owner confirms a configuration change on this phone. */
export async function authorizeBleManagement(
  session: Session,
  info: ScreenInfo,
) {
  if (!info.management?.required) return;
  const challenge = await session.call<{ required: boolean; nonce: string }>(
    "management_challenge",
  );
  if (!challenge.required || !/^[A-Za-z0-9_-]{43}$/.test(challenge.nonce))
    throw new Error(
      "This screen did not provide a valid management challenge.",
    );
  const proof = await createManagementGrant(info.device_id, challenge.nonce);
  await session.call("management_approve", { grant: proof.grant });
}
