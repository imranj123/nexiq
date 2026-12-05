import { expect, it } from "@jest/globals";
import { reportOverview } from "../reports";
import type { UptimeDevice } from "../api";

it("keeps a large fleet overview bounded and puts an offline screen first", () => {
  const devices: UptimeDevice[] = Array.from({ length: 1000 }, (_, index) => ({ device_id: String(index), name: `Screen ${index}`, online: true, uptime_pct: 98, online_hours: 23.52, expected_hours: 24 }));
  devices[999] = { ...devices[999], online: false, uptime_pct: 100 };
  const result = reportOverview(devices);
  expect(result.attentionCount).toBe(1000);
  expect(result.attention).toHaveLength(5);
  expect(result.charted).toHaveLength(7);
  expect(result.charted[0].device_id).toBe("999");
  expect(devices[0].device_id).toBe("0");
});

it("shows a healthy fleet without attention rows", () => {
  expect(reportOverview([{ device_id: "a", name: "Lobby", online: true, uptime_pct: 100, online_hours: 24, expected_hours: 24 }]).attentionCount).toBe(0);
});
