import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { HttpResponse } from "msw";
import { afterEach, beforeEach, describe, expect, it } from "vitest";
import { routes } from "@/entries/org/routes";
import { renderPage } from "@/test/render";
import { api, server } from "@/test/server";
import { resetUploads, uploadConfig } from "./upload-store";

// The library uploads files straight to storage with progress and cancel,
// imports links once, shows each item's state (processing, failed and why),
// and previews what is ready.

const base = {
  folder_id: null,
  tags: [],
  version: 1,
  renditions: [],
  created_at: "2026-09-27T08:00:00Z",
};

const ready = {
  ...base,
  id: "med_ready",
  name: "Promo",
  kind: "video",
  status: "ready" as const,
  url: "https://media.content.test/media/org/abc?sig=1",
  thumbnail_url: "https://media.content.test/thumbs/org/abc.jpg?sig=1",
  duration_ms: 42_000,
  width: 1920,
  height: 1080,
  size: 50_000_000,
  renditions: [
    { profile: "original" as const, size: 50_000_000, width: 1920, height: 1080 },
    { profile: "h264" as const, size: 30_000_000, width: 1920, height: 1080 },
    { profile: "hevc" as const, size: 20_000_000, width: 1920, height: 1080 },
  ],
};
const processing = {
  ...base,
  id: "med_proc",
  name: "Menu board",
  kind: "image",
  status: "processing" as const,
  url: "",
};
const failed = {
  ...base,
  id: "med_bad",
  name: "Broken",
  kind: "video",
  status: "failed" as const,
  error: "unsupported_type",
  url: "",
};

describe("media library", () => {
  beforeEach(() => {
    window.__NEXIQ__ = { kind: "tenant", slug: "acme", app_url: "", admin_url: "" };
  });
  afterEach(() => {
    delete window.__NEXIQ__;
    resetUploads();
    uploadConfig.putPart = undefined;
  });

  it("shows each item's state, and previews what is ready", async () => {
    server.use(api("get", "/v1/media", { items: [ready, processing, failed] }));
    const user = userEvent.setup();
    renderPage(routes, "/content");
    const grid = await screen.findByRole("list", { name: "Media" }, { timeout: 3000 });
    expect(within(grid).getByText("Processing")).toBeVisible();
    expect(within(grid).getByText("Not an image or video screens can show.")).toBeVisible();
    expect(within(grid).getByText("0:42")).toBeVisible();
    expect(screen.getByRole("button", { name: "Preview Menu board" })).toBeDisabled();

    await user.click(screen.getByRole("button", { name: "Preview Promo" }));
    const dialog = await screen.findByRole("dialog");
    const video = within(dialog).getByLabelText("Preview of Promo");
    expect(video).toHaveAttribute("src", ready.url);
    expect(video).toHaveAttribute("poster", ready.thumbnail_url);
    expect(dialog).toHaveTextContent("1920 × 1080 · 0:42 · 50 MB");
    expect(dialog).toHaveTextContent("HEVC (Pi 5)");
  });

  it("uploads chosen files in parts, with progress, into the open folder", async () => {
    const created: unknown[] = [];
    let release: () => void = () => {};
    const gate = new Promise<void>((r) => (release = r));
    uploadConfig.putPart = async (_url, body, onProgress) => {
      onProgress(body.size / 2);
      await gate;
      return '"etag"';
    };
    server.use(
      api(
        "post",
        "/v1/media/uploads",
        async (req) => {
          created.push(await req.json());
          return {
            id: "upl_1",
            media: { ...processing, status: "uploading" as const },
            part_size: 8 * 1024 * 1024,
            part_count: 1,
            expires_at: "2026-09-28T00:00:00Z",
            parts: [{ number: 1, size: 1000, url: "https://media.content.test/p1" }],
          };
        },
        201,
      ),
      api("post", "/v1/media/uploads/{id}/complete", { ...processing }),
    );
    const user = userEvent.setup();
    renderPage(routes, "/content?add=1");
    const dialog = await screen.findByRole("dialog", {}, { timeout: 3000 });
    const input = dialog.querySelector<HTMLInputElement>("#media-files")!;
    await user.upload(
      input,
      new File([new Uint8Array(1000)], "menu board.png", { type: "image/png" }),
    );

    const tray = await screen.findByRole("region", { name: "Uploads" });
    expect(within(tray).getByText("menu board")).toBeVisible();
    await waitFor(() => expect(within(tray).getByText("500 B of 1 KB")).toBeVisible());
    expect(created).toEqual([{ name: "menu board", content_type: "image/png", size: 1000 }]);

    release();
    await waitFor(() => expect(screen.queryByRole("region", { name: "Uploads" })).toBeNull());
  });

  it("cancels an upload, which aborts it", async () => {
    let aborted = 0;
    uploadConfig.putPart = (_url, _body, _progress, signal) =>
      new Promise((_resolve, reject) =>
        signal.addEventListener("abort", () => reject(new DOMException("aborted", "AbortError"))),
      );
    server.use(
      api(
        "post",
        "/v1/media/uploads",
        {
          id: "upl_1",
          media: { ...processing, status: "uploading" as const },
          part_size: 8 * 1024 * 1024,
          part_count: 1,
          expires_at: "2026-09-28T00:00:00Z",
          parts: [{ number: 1, size: 10, url: "https://media.content.test/p1" }],
        },
        201,
      ),
      api("delete", "/v1/media/uploads/{id}", () => {
        aborted++;
        return new HttpResponse(null, { status: 204 });
      }),
    );
    const user = userEvent.setup();
    renderPage(routes, "/content?add=1");
    const dialog = await screen.findByRole("dialog", {}, { timeout: 3000 });
    await user.upload(
      dialog.querySelector<HTMLInputElement>("#media-files")!,
      new File([new Uint8Array(10)], "clip.mp4", { type: "video/mp4" }),
    );
    await user.click(await screen.findByRole("button", { name: "Cancel clip" }));
    await waitFor(() => expect(aborted).toBe(1));
    await waitFor(() => expect(screen.queryByRole("region", { name: "Uploads" })).toBeNull());
  });

  it("imports a link once", async () => {
    let body: unknown;
    server.use(
      api(
        "post",
        "/v1/media",
        async (req) => {
          body = await req.json();
          return { ...processing, status: "importing" as const };
        },
        201,
      ),
    );
    const user = userEvent.setup();
    renderPage(routes, "/content?add=1");
    const dialog = await screen.findByRole("dialog", {}, { timeout: 3000 });
    await user.click(within(dialog).getByRole("tab", { name: "From a link" }));
    await user.type(within(dialog).getByLabelText("Link"), "https://example.com/menu.png");
    await user.type(within(dialog).getByLabelText("Name"), "Menu");
    await user.click(within(dialog).getByRole("button", { name: "Import" }));
    await waitFor(() =>
      expect(body).toEqual({ name: "Menu", url: "https://example.com/menu.png", kind: "image" }),
    );
  });
});
