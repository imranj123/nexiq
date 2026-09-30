import type { Schemas } from "@/api/client";

/** Still being sent, fetched or converted: screens can't show it yet. */
export const mediaBusy = (m: Pick<Schemas["MediaAsset"], "status">) =>
  m.status === "uploading" || m.status === "importing" || m.status === "processing";

const problems: Record<string, string> = {
  unsupported_type: "Not an image or video screens can show.",
  too_large: "Too large.",
  unreadable: "The file is damaged or unreadable.",
  infected: "A virus scan flagged this file.",
  fetch_failed: "Couldn't fetch it from its link.",
  internal: "Something went wrong on our side. Try again.",
};

/** Why media failed, in words. */
export function mediaProblem(code?: string): string {
  return (code && problems[code]) || "It couldn't be processed.";
}
