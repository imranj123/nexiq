import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { DeviceScreenPreview } from "./device-screen-preview";
import type { Device } from "./queries";

const base = {
  id: "dev_1",
  name: "Lobby",
  model: "rpi",
  status: "active" as const,
  online: true,
  last_seen: null,
  workspace_id: null,
  playlist_id: null,
  layout_id: null,
  group_id: null,
  tags: [],
  capabilities: [],
  telemetry: {},
  created_at: "2026-01-01T00:00:00Z",
  manifest_version: 2,
  applied_manifest_version: 2,
  manifest_status: "applied" as const,
} satisfies Device;

describe("DeviceScreenPreview", () => {
  it("shows offline fallback", () => {
    render(<DeviceScreenPreview device={{ ...base, online: false }} />);
    expect(screen.getByText(/Screen offline/)).toBeInTheDocument();
  });

  it("shows nothing assigned when online without content", () => {
    render(<DeviceScreenPreview device={base} />);
    expect(screen.getByText("Nothing assigned yet")).toBeInTheDocument();
  });
});
