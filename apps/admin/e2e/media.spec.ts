import { crc32, deflateSync } from "node:zlib";
import { at, auth, expect, test } from "./support";

test.use({ storageState: auth.owner });

/** A solid-colour PNG, width × height. */
function png(width: number, height: number): Buffer {
  const chunk = (type: string, data: Buffer) => {
    const len = Buffer.alloc(4);
    len.writeUInt32BE(data.length);
    const body = Buffer.concat([Buffer.from(type, "ascii"), data]);
    const crc = Buffer.alloc(4);
    crc.writeUInt32BE(crc32(body));
    return Buffer.concat([len, body, crc]);
  };
  const header = Buffer.alloc(13);
  header.writeUInt32BE(width, 0);
  header.writeUInt32BE(height, 4);
  header.set([8, 2, 0, 0, 0], 8); // 8-bit RGB
  const row = Buffer.concat([Buffer.from([0]), Buffer.alloc(width * 3, 0x3c)]);
  const pixels = Buffer.concat(Array.from({ length: height }, () => row));
  return Buffer.concat([
    Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a]),
    chunk("IHDR", header),
    chunk("IDAT", deflateSync(pixels)),
    chunk("IEND", Buffer.alloc(0)),
  ]);
}

test("an image goes from the browser straight to storage, then to the library", async ({
  page,
}) => {
  const name = `Menu ${Date.now()}`;
  await page.goto(at("acme", "/content?add=1"));
  const dialog = page.getByRole("dialog", { name: "Add media" });
  await expect(dialog).toBeVisible();
  // The parts go to the bucket's origin: the page's policy must allow it.
  const part = page.waitForResponse((r) => r.request().method() === "PUT");
  await dialog.locator("#media-files").setInputFiles({
    name: `${name}.png`,
    mimeType: "image/png",
    buffer: png(320, 180),
  });
  expect((await part).status()).toBe(200);

  const card = page.getByRole("listitem").filter({ hasText: name });
  await expect(card).toBeVisible();
  const preview = card.getByRole("button", { name: `Preview ${name}` });
  // The media worker (ffmpeg) checks it and makes the thumbnail.
  await expect(preview).toBeEnabled({ timeout: 30_000 });
  await expect
    .poll(() => card.locator("img").evaluate((i: HTMLImageElement) => i.naturalWidth))
    .toBeGreaterThan(0);
  await preview.click();
  const view = page.getByRole("dialog", { name });
  await expect(view).toContainText("320 × 180");
  await expect(view.getByRole("img", { name })).toHaveJSProperty("naturalWidth", 320);
});
