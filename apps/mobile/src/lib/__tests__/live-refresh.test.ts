import { afterEach, beforeEach, describe, expect, it, jest } from "@jest/globals";
import { startLiveRefresh } from "../live-refresh";

// Fleet and a screen's page loaded once: a screen going offline, or new
// stats, showed only after pulling to refresh.
describe("live refresh", () => {
  beforeEach(() => {
    jest.useFakeTimers();
  });
  afterEach(() => {
    jest.useRealTimers();
  });

  function appState() {
    let listener: ((s: string) => void) | undefined;
    return {
      current: "active",
      addEventListener: (_: "change", l: (s: string) => void) => {
        listener = l;
        return { remove: () => (listener = undefined) };
      },
      set(s: string) {
        this.current = s;
        listener?.(s);
      },
    };
  }

  it("starts when the app state is not known yet", async () => {
    const load = jest.fn(async () => {});
    const stop = startLiveRefresh(load, 5_000, {
      currentState: null,
      addEventListener: () => ({ remove: () => {} }),
    });
    await jest.advanceTimersByTimeAsync(5_000);
    expect(load).toHaveBeenCalledTimes(1);
    stop();
  });

  it("reloads on a steady beat while in the foreground, and stops", async () => {
    const load = jest.fn(async () => {});
    const app = appState();
    const stop = startLiveRefresh(load, 10_000, app);
    await jest.advanceTimersByTimeAsync(30_000);
    expect(load).toHaveBeenCalledTimes(3);

    app.set("background");
    await jest.advanceTimersByTimeAsync(30_000);
    expect(load).toHaveBeenCalledTimes(3);

    app.set("active"); // back: refresh at once, then on the beat
    await jest.advanceTimersByTimeAsync(0);
    expect(load).toHaveBeenCalledTimes(4);
    await jest.advanceTimersByTimeAsync(10_000);
    expect(load).toHaveBeenCalledTimes(5);

    stop();
    await jest.advanceTimersByTimeAsync(60_000);
    expect(load).toHaveBeenCalledTimes(5);
  });

  it("never runs two loads at once", async () => {
    let finish: () => void = () => {};
    const load = jest.fn(() => new Promise<void>((r) => (finish = r)));
    const stop = startLiveRefresh(load, 1_000, appState());
    await jest.advanceTimersByTimeAsync(5_000);
    expect(load).toHaveBeenCalledTimes(1);
    finish();
    await jest.advanceTimersByTimeAsync(1_000);
    expect(load).toHaveBeenCalledTimes(2);
    stop();
  });
});
