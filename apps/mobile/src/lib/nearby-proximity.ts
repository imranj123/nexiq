import type { Found } from "./ble/radio";

/** Advertising is noisy: require repeated close readings and respect dismissal. */
export class NearbyProximity {
  private samples = new Map<
    string,
    { first: number; last: number; count: number }
  >();
  private muted = new Map<string, number>();

  reset() {
    this.samples.clear();
  }

  observe(device: Found, now: number): boolean {
    for (const [id, sample] of this.samples)
      if (now - sample.last > 4000) this.samples.delete(id);
    for (const [id, until] of this.muted)
      if (now >= until) this.muted.delete(id);
    if (
      device.service !== "setup" ||
      !Number.isFinite(device.rssi) ||
      device.rssi === 127 ||
      device.rssi < -70
    ) {
      this.samples.delete(device.id);
      return false;
    }
    if (this.muted.has(device.id)) return false;
    const previous = this.samples.get(device.id);
    const sample =
      previous && now - previous.first <= 4000
        ? { ...previous, last: now, count: previous.count + 1 }
        : { first: now, last: now, count: 1 };
    this.samples.set(device.id, sample);
    if (this.samples.size > 100)
      this.samples.delete(this.samples.keys().next().value!);
    if (sample.count < 3 || now - sample.first < 600) return false;
    this.samples.delete(device.id);
    this.muted.set(device.id, now + 5 * 60_000);
    if (this.muted.size > 256)
      this.muted.delete(this.muted.keys().next().value!);
    return true;
  }
}
