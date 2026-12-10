import { describe, expect, it } from "@jest/globals";
import { LiveInputQueue } from "../live-input";

describe("live input", () => {
  it("preserves press order without locking the controls", async () => {
    const queue = new LiveInputQueue();
    const calls: number[] = [];
    let finish!: () => void;
    const first = queue.send(async () => {
      calls.push(1);
      await new Promise<void>((resolve) => {
        finish = resolve;
      });
      return "sent";
    });
    const second = queue.send(async () => {
      calls.push(2);
      return "sent";
    });
    await Promise.resolve();
    expect(calls).toEqual([1]);
    finish();
    await Promise.all([first, second]);
    expect(calls).toEqual([1, 2]);
  });

  it("discards pending presses after a connection failure", async () => {
    const queue = new LiveInputQueue();
    let executed = false;
    const failed = queue.send(async () => {
      throw new Error("offline");
    });
    const next = queue.send(async () => {
      executed = true;
    });
    await expect(failed).rejects.toThrow("offline");
    await expect(next).rejects.toThrow("expired");
    expect(executed).toBe(false);
    await expect(queue.send(async () => "sent")).resolves.toBe("sent");
  });

  it("discards keys that waited two seconds locally", async () => {
    const queue = new LiveInputQueue();
    let now = 0;
    let executed = false;
    const result = queue.send(
      async () => {
        executed = true;
      },
      () => now,
    );
    now = 2000;
    await expect(result).rejects.toThrow("expired");
    expect(executed).toBe(false);
  });
});
