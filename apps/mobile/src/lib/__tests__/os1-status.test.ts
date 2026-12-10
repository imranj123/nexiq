import { expect, it } from "@jest/globals";
import type { Device } from "@/lib/api";
import { homeDelivery, os1Status } from "../os1-status";
const device = (value: Partial<Device> = {}) =>
  ({
    telemetry: {},
    online: true,
    manifest_version: 5,
    applied_manifest_version: 4,
    home_preferences_version: 3,
    ...value,
  }) as Device;
it("does not invent capabilities or management authority on older firmware", () => {
  expect(os1Status(device())).toMatchObject({
    outputs: [],
    unlocked: false,
    recovery: false,
    reset: false,
  });
});
it("reads only physical HDMI ports and clamps mode deadlines", () => {
  const status = os1Status(
    device({
      telemetry: {
        status: {
          display: {
            outputs: [
              { port: "wrong", mode_control: true },
              {
                port: "HDMI-A-1",
                primary: true,
                mode_control: true,
                trial_seconds: 99,
                trial_state: "testing",
                trial_id: "cmd_trial",
                modes: ["720p", null],
              },
            ],
          },
        },
      },
    }),
  );
  expect(status.outputs).toHaveLength(1);
  expect(status.outputs[0]).toMatchObject({
    control: true,
    seconds: 15,
    modes: ["720p"],
    trial: "cmd_trial",
  });
});
it("waits for the actual Home policy version on current firmware", () => {
  expect(
    homeDelivery(
      device({
        telemetry: { status: { system: { home_version: 2 } } },
        applied_manifest_version: 5,
        manifest_status: "applied",
      }),
    ),
  ).toContain("waiting");
  expect(
    homeDelivery(
      device({ telemetry: { status: { system: { home_version: 3 } } } }),
    ),
  ).toBe("Applied on the display");
});
it("uses a real manifest acknowledgment on older firmware", () => {
  expect(homeDelivery(device())).toContain("waiting");
  expect(
    homeDelivery(
      device({ applied_manifest_version: 5, manifest_status: "partial" }),
    ),
  ).toContain("waiting");
  expect(
    homeDelivery(
      device({ applied_manifest_version: 5, manifest_status: "applied" }),
    ),
  ).toBe("Applied on the display");
  expect(homeDelivery(device({ online: false }))).toContain("offline");
});
