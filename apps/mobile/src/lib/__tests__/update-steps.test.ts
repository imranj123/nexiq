import { describe, expect, it } from "@jest/globals";
import { failureSentence, fleetUpdates, notesLines, outcome, updateSteps } from "../update-steps";

describe("update steps", () => {
  it("marks what's done, what's running and what's next", () => {
    const steps = updateSteps("installing", 0.62);
    expect(steps.map((s) => [s.label, s.state])).toEqual([
      ["Downloaded", "done"],
      ["Checked the download", "done"],
      ["Installing", "active"],
      ["Restarting", "todo"],
      ["Checking it works", "todo"],
    ]);
    expect(steps[2].progress).toBe(0.62);
    expect(steps[0].progress).toBeUndefined();
  });

  it("shows download progress while downloading, and nothing running before", () => {
    const steps = updateSteps("downloading", 0.4);
    expect(steps[0]).toMatchObject({ label: "Downloading", state: "active", progress: 0.4 });
    expect(updateSteps("offered").every((s) => s.state === "todo")).toBe(true);
    expect(updateSteps("deferred").every((s) => s.state === "todo")).toBe(true);
  });

  it("names how an update ended", () => {
    expect(outcome({ phase: "succeeded", version: "0.0.5" })).toEqual({ tone: "positive", title: "Updated to 0.0.5" });
    expect(outcome({ phase: "rolled_back", version: "0.0.5", from_version: "0.0.4" })).toMatchObject({
      tone: "error",
      title: "0.0.5 didn't start properly",
      body: "The screen went back to 0.0.4 on its own.",
    });
    const failed = outcome({
      phase: "failed",
      version: "0.0.5",
      error_code: "install_failed",
      error: "Failed creating mount path '/mnt/rauc/bundle': Read-only file system",
    });
    expect(failed).toMatchObject({ tone: "error", title: "0.0.5 couldn't be installed" });
    expect(failed?.body).toBe("The screen couldn't install it. Nothing changed on the screen.");
    expect(failed?.detail).toBe("Failed creating mount path '/mnt/rauc/bundle': Read-only file system");
    expect(outcome({ phase: "installing", version: "0.0.5" })).toBeNull();
  });

  it("has a sentence for every error code the screen sends, and one for the rest", () => {
    for (const code of ["checksum_mismatch", "download_failed", "no_space", "install_failed", "new_slot_not_booted", "timeout"]) {
      expect(failureSentence(code)).not.toBe(failureSentence("something_new"));
    }
    expect(failureSentence(undefined)).toBe(failureSentence("something_new"));
  });

  it("splits release notes into lines, dropping bullets and blanks", () => {
    expect(notesLines("- Faster boot\n\n* Wi-Fi signal on the TV\n• No black flash\n")).toEqual([
      "Faster boot",
      "Wi-Fi signal on the TV",
      "No black flash",
    ]);
    expect(notesLines("Wi-Fi signal and address in status; no black flash")).toEqual([
      "Wi-Fi signal and address in status",
      "no black flash",
    ]);
    expect(notesLines(undefined)).toEqual([]);
  });
});

describe("fleet updates", () => {
  it("says how many screens can update, and to what", () => {
    const d = (id: string, name: string, update_available?: string) => ({ id, name, update_available });
    expect(fleetUpdates([d("a", "Lobby"), d("b", "Bar")])).toBeNull();
    expect(fleetUpdates([d("a", "Lobby", "0.0.5"), d("b", "Bar")])).toEqual({
      title: "Lobby can update to 0.0.5",
      meta: "See what's new",
      deviceId: "a",
    });
    expect(fleetUpdates([d("a", "Lobby", "0.0.5"), d("b", "Bar", "0.0.5"), d("c", "", "0.0.4")])).toEqual({
      title: "3 screens can update",
      meta: "To 0.0.5 · starting with Lobby",
      deviceId: "a",
    });
  });
});
