#!/usr/bin/env node
// Draws the NEXIQ app icon and writes every size Expo references.
//
//   node scripts/make-app-icon.mjs
//
// The mark is the NEXIQ glyph cut out of the nine-lobed "cookie" that frames
// the hero on login and onboarding, so the icon and the app agree on their
// shape language.
//
// Everything is rasterised here rather than via an image library — there is no
// ImageMagick, sharp or PIL on this machine, and a build-only dependency is not
// worth it for six flat PNGs. Node's zlib is enough to write a PNG.
//
// This writes source assets only. `expo prebuild` generates the native mipmaps
// and splash drawables from them — writing those here too would leave .png and
// .webp copies of the same resource and fail the build.

import { deflateSync } from "node:zlib";
import { writeFile } from "node:fs/promises";
import { join } from "node:path";

const OUT_DIR = "assets/images";

const INK = [0xf5, 0xf5, 0xf5]; // brand light
const GROUND = [0x0a, 0x0a, 0x0a]; // brand near-black

/** Lobe count and depth of the cookie shape. Matches the in-app hero. */
const LOBES = 9;
const LOBE_DEPTH = 0.08;
/**
 * Puts a lobe straight up. With an odd lobe count the shape is only
 * mirror-symmetric about the vertical axis at this phase — at phase 0 a lobe
 * points right and a valley left, which shifts the mark off centre.
 */
const LOBE_PHASE = Math.PI / 2;

/** Supersampling factor per axis. 4 gives clean edges on the scallops. */
const SS = 4;

/** Mark size as a fraction of the cookie radius, along its longest side. */
const MARK_SCALE = 1.05;

/**
 * How far the front plane is grown when it is cut out of the rear fin, as a
 * fraction of its own size. The source SVG relies on an even-odd overlap for
 * the seam between the planes, which lands as a hairline at icon scale; this
 * opens it into a gap that still reads at 48dp.
 */
const PLANE_GAP = 0.05;

/**
 * The glow baked into the splash icon.
 *
 * Android 12's splash screen is a platform window: the background is a single
 * colour and the icon is masked to a 192dp circle, so there is nowhere to put a
 * moving backdrop. Painting the glow into the icon itself is the only surface
 * available — and because every blob fades to fully transparent well inside the
 * mask, the circle edge never shows. It hands over to the animated `M3Glow` on
 * the JS launch screen, which picks up the same three roles in the same places.
 *
 * The blobs sit just outside the cookie and are masked out of its silhouette,
 * so the glow reads as a coloured halo and the planes cut out of the mark stay
 * the background colour instead of filling with light.
 *
 * Colours are the Material baseline dark roles from `src/theme/material.ts`.
 * This is a static asset, so it cannot follow the wallpaper the way the runtime
 * palette does.
 */
const SPLASH_BLOBS = [
  { colour: [0xd0, 0xbc, 0xff], at: [-0.22, -0.2], sigma: 0.13, peak: 0.5 }, // primary
  { colour: [0xef, 0xb8, 0xc8], at: [0.24, 0.14], sigma: 0.12, peak: 0.44 }, // tertiary
  { colour: [0xcc, 0xc2, 0xdc], at: [-0.06, 0.28], sigma: 0.115, peak: 0.38 }, // secondary
];

/**
 * Where the glow starts fading out, and where it reaches zero. Canvas radii.
 * Zero lands at 0.485 — 85dp out on a 176dp drawable, inside the 96dp mask —
 * so the circle the system cuts never crosses anything but empty pixels.
 */
const GLOW_FADE_FROM = 0.33;
const GLOW_FADE_TO = 0.485;

// ── PNG encoding ────────────────────────────────────────────────────────────

const CRC_TABLE = (() => {
  const table = new Int32Array(256);
  for (let n = 0; n < 256; n++) {
    let c = n;
    for (let k = 0; k < 8; k++) c = c & 1 ? 0xedb88320 ^ (c >>> 1) : c >>> 1;
    table[n] = c;
  }
  return table;
})();

function crc32(buffer) {
  let c = 0xffffffff;
  for (const byte of buffer) c = CRC_TABLE[(c ^ byte) & 0xff] ^ (c >>> 8);
  return (c ^ 0xffffffff) >>> 0;
}

function chunk(type, data) {
  const head = Buffer.alloc(8);
  head.writeUInt32BE(data.length, 0);
  head.write(type, 4, "ascii");
  const crc = Buffer.alloc(4);
  crc.writeUInt32BE(crc32(Buffer.concat([head.subarray(4), data])), 0);
  return Buffer.concat([head, data, crc]);
}

/** Encodes RGBA bytes as a PNG. One filter byte (none) per scanline. */
function encodePng(rgba, size) {
  const raw = Buffer.alloc((size * 4 + 1) * size);
  for (let y = 0; y < size; y++) {
    const at = y * (size * 4 + 1);
    raw[at] = 0;
    rgba.copy(raw, at + 1, y * size * 4, (y + 1) * size * 4);
  }
  const ihdr = Buffer.alloc(13);
  ihdr.writeUInt32BE(size, 0);
  ihdr.writeUInt32BE(size, 4);
  ihdr[8] = 8; // bit depth
  ihdr[9] = 6; // colour type: RGBA
  return Buffer.concat([
    Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a]),
    chunk("IHDR", ihdr),
    chunk("IDAT", deflateSync(raw, { level: 9 })),
    chunk("IEND", Buffer.alloc(0)),
  ]);
}

// ── Geometry ────────────────────────────────────────────────────────────────

/** Inside the nine-lobed cookie of base radius `r`, centred on (cx, cy). */
function inCookie(x, y, cx, cy, r) {
  const dx = x - cx;
  const dy = y - cy;
  const distance = Math.hypot(dx, dy);
  const edge = r * (1 + LOBE_DEPTH * Math.cos(LOBES * Math.atan2(dy, dx) + LOBE_PHASE));
  return distance <= edge;
}

function inPolygon(x, y, points) {
  let inside = false;
  for (let i = 0, j = points.length - 1; i < points.length; j = i++) {
    const [xi, yi] = points[i];
    const [xj, yj] = points[j];
    if (yi > y !== yj > y && x < ((xj - xi) * (y - yi)) / (yj - yi) + xi) inside = !inside;
  }
  return inside;
}

/**
 * The NEXIQ mark: two isometric planes, authored as SVG on a 1000x1000 canvas.
 * Absolute `M`/`L`/`C`/`Z` only.
 */
const MARK_VIEWBOX = 1000;
const MARK_PATHS = [
  "M 195 186 C 162 186 136 212 136 244 L 136 820 C 136 852 162 878 195 878 L 272 878 C 285 878 296 867 296 854 L 296 732 C 296 718 307 706 321 706 L 334 706 C 345 706 355 712 361 722 L 696 925 C 728 944 768 925 768 888 L 768 530 C 768 511 758 494 742 483 L 238 193 C 226 188 211 186 195 186 Z",
  "M 486 218 C 458 234 440 265 440 299 L 440 306 C 440 314 445 321 452 325 L 760 504 C 776 514 786 531 786 550 L 786 758 C 786 770 800 777 810 771 L 952 684 C 964 677 972 664 972 650 L 972 46 C 972 32 958 23 946 30 L 486 218 Z",
];

/** Segments per cubic. 24 is smooth well past the largest canvas we render. */
const CURVE_STEPS = 24;

/** Flattens one path's cubics into a polygon of points, in SVG coordinates. */
function flattenPath(d) {
  const tokens = d.match(/[MLCZ]|-?\d*\.?\d+/gi) ?? [];
  const points = [];
  let i = 0;
  let x = 0;
  let y = 0;

  while (i < tokens.length) {
    const cmd = tokens[i++];
    if (cmd === "Z") break;
    if (cmd === "M" || cmd === "L") {
      x = Number(tokens[i++]);
      y = Number(tokens[i++]);
      points.push([x, y]);
    } else if (cmd === "C") {
      const x1 = Number(tokens[i++]);
      const y1 = Number(tokens[i++]);
      const x2 = Number(tokens[i++]);
      const y2 = Number(tokens[i++]);
      const x3 = Number(tokens[i++]);
      const y3 = Number(tokens[i++]);
      for (let step = 1; step <= CURVE_STEPS; step++) {
        const t = step / CURVE_STEPS;
        const u = 1 - t;
        points.push([
          u * u * u * x + 3 * u * u * t * x1 + 3 * u * t * t * x2 + t * t * t * x3,
          u * u * u * y + 3 * u * u * t * y1 + 3 * u * t * t * y2 + t * t * t * y3,
        ]);
      }
      x = x3;
      y = y3;
    }
  }
  return points;
}

/** Grows a polygon about its own centroid. */
function grow(points, factor) {
  const cx = points.reduce((sum, [px]) => sum + px, 0) / points.length;
  const cy = points.reduce((sum, [, py]) => sum + py, 0) / points.length;
  return points.map(([px, py]) => [
    cx + (px - cx) * factor,
    cy + (py - cy) * factor,
  ]);
}

/**
 * The mark scaled to sit inside a cookie of radius `r`, centred on (cx, cy).
 * Scaled by its longest side so the two planes keep their proportions.
 */
function markPolygons(cx, cy, r) {
  const shapes = MARK_PATHS.map(flattenPath);
  const all = shapes.flat();
  const xs = all.map(([px]) => px);
  const ys = all.map(([, py]) => py);
  const minX = Math.min(...xs);
  const maxX = Math.max(...xs);
  const minY = Math.min(...ys);
  const maxY = Math.max(...ys);

  const scale = (r * MARK_SCALE) / Math.max(maxX - minX, maxY - minY);
  const offsetX = cx - ((minX + maxX) / 2) * scale;
  const offsetY = cy - ((minY + maxY) / 2) * scale;

  const placed = shapes.map((shape) =>
    shape.map(([px, py]) => [px * scale + offsetX, py * scale + offsetY]),
  );

  const [front, rear] = placed;
  return { front, rear, seam: grow(front, 1 + PLANE_GAP) };
}

function smoothstep(edge0, edge1, x) {
  const t = Math.min(1, Math.max(0, (x - edge0) / (edge1 - edge0)));
  return t * t * (3 - 2 * t);
}

/**
 * The glow at one pixel, as straight (non-premultiplied) RGBA in 0..1.
 *
 * Gaussian falloff per blob, composited source-over in blob order, then faded
 * to nothing before the mask edge. No supersampling — it has no hard edges to
 * alias.
 */
function glowAt(x, y, size) {
  const centre = size / 2;
  let out = [0, 0, 0];
  let alpha = 0;

  for (const blob of SPLASH_BLOBS) {
    const dx = (x - centre) / size - blob.at[0];
    const dy = (y - centre) / size - blob.at[1];
    const d = Math.hypot(dx, dy) / blob.sigma;
    const a = blob.peak * Math.exp((-d * d) / 2);
    if (a <= 0.0005) continue;
    const combined = a + alpha * (1 - a);
    for (let c = 0; c < 3; c++) {
      out[c] = (blob.colour[c] * a + out[c] * alpha * (1 - a)) / combined;
    }
    alpha = combined;
  }

  const r = Math.hypot(x - centre, y - centre) / size;
  return [out, alpha * (1 - smoothstep(GLOW_FADE_FROM, GLOW_FADE_TO, r))];
}

/**
 * Renders the mark.
 *
 * @param size        canvas edge in px
 * @param radiusRatio cookie radius as a fraction of the canvas
 * @param ground      background colour, or null for transparent
 * @param ink         mark colour
 * @param glow        paint the splash glow behind the mark
 */
function render(size, radiusRatio, ground, ink, glow = false) {
  const rgba = Buffer.alloc(size * size * 4);
  const centre = size / 2;
  const radius = size * radiusRatio;
  const mark = markPolygons(centre, centre, radius);
  const step = 1 / SS;
  const offset = step / 2;

  for (let y = 0; y < size; y++) {
    for (let x = 0; x < size; x++) {
      let hits = 0;
      let cookieHits = 0;
      for (let sy = 0; sy < SS; sy++) {
        for (let sx = 0; sx < SS; sx++) {
          const px = x + offset + sx * step;
          const py = y + offset + sy * step;
          if (!inCookie(px, py, centre, centre, radius)) continue;
          cookieHits++;
          // The front plane cuts the rear fin, with the cut taken from a grown
          // copy so the two read as separate planes rather than one blob.
          const inFront = inPolygon(px, py, mark.front);
          const inRear =
            inPolygon(px, py, mark.rear) && !inPolygon(px, py, mark.seam);
          if (inFront || inRear) continue;
          hits++;
        }
      }

      const coverage = hits / (SS * SS);
      const at = (y * size + x) * 4;
      if (glow) {
        // Mark over glow, both straight alpha, composited source-over.
        // Held out of the cookie's silhouette — the mark is opaque over it
        // anyway, and letting it through would light up the cutout planes.
        const [tint, glowAlpha] = glowAt(x + 0.5, y + 0.5, size);
        const tintAlpha = glowAlpha * (1 - cookieHits / (SS * SS));
        const outAlpha = coverage + tintAlpha * (1 - coverage);
        for (let c = 0; c < 3; c++) {
          rgba[at + c] = outAlpha
            ? Math.round(
                (ink[c] * coverage + tint[c] * tintAlpha * (1 - coverage)) / outAlpha,
              )
            : 0;
        }
        rgba[at + 3] = Math.round(outAlpha * 255);
      } else if (ground) {
        // Flat icon: composite the mark straight onto the ground.
        for (let c = 0; c < 3; c++) {
          rgba[at + c] = Math.round(ground[c] + (ink[c] - ground[c]) * coverage);
        }
        rgba[at + 3] = 255;
      } else {
        rgba[at] = ink[0];
        rgba[at + 1] = ink[1];
        rgba[at + 2] = ink[2];
        rgba[at + 3] = Math.round(coverage * 255);
      }
    }
  }
  return rgba;
}

function solid(size, colour) {
  const rgba = Buffer.alloc(size * size * 4);
  for (let i = 0; i < size * size; i++) {
    rgba[i * 4] = colour[0];
    rgba[i * 4 + 1] = colour[1];
    rgba[i * 4 + 2] = colour[2];
    rgba[i * 4 + 3] = 255;
  }
  return rgba;
}

// ── Outputs ─────────────────────────────────────────────────────────────────
//
// Adaptive icon layers are masked by the launcher, and only the central ~61% of
// the canvas is guaranteed visible — hence the smaller radius on those.

const OUTPUTS = [
  { file: "icon.png", size: 1024, run: (s) => render(s, 0.42, GROUND, INK) },
  { file: "favicon.png", size: 96, run: (s) => render(s, 0.42, GROUND, INK) },
  { file: "android-icon-background.png", size: 1024, run: (s) => solid(s, GROUND) },
  { file: "android-icon-foreground.png", size: 1024, run: (s) => render(s, 0.26, null, INK) },
  { file: "android-icon-monochrome.png", size: 1024, run: (s) => render(s, 0.26, null, [255, 255, 255]) },
  // The mark keeps its on-screen size (~101dp) via `imageWidth: 176` in
  // app.json; the smaller radius here is what buys the glow its room.
  // The splash: the mark alone, no glow, on every platform. (It once had the
  // glow painted in, which Android's round mask clipped into a halo.)
  { file: "splash-icon.png", size: 1024, run: (s) => render(s, 0.286, null, INK) },
  // The light splash. Same geometry and the same glow — the blobs are brand
  // colours rather than a white halo, so they composite over a light ground
  // unchanged — with the mark inked in the near-black instead.
  { file: "splash-icon-light.png", size: 1024, run: (s) => render(s, 0.286, null, GROUND) },
  // The iOS icon's one layer, for the Icon Composer bundle in
  // `assets/nexiq.icon`: the ink cookie with the mark cut out, transparent
  // around it. iOS supplies the ground (the bundle's fill) and renders this as
  // Liquid Glass, so it must stay a flat, single-colour shape — no glow.
  // The logo on its own, filling its canvas: the first onboarding slide.
  // Light for dark themes, near-black for light ones.
  { file: "logo-mark.png", size: 512, run: (s) => render(s, 0.44, null, INK) },
  { file: "logo-mark-light.png", size: 512, run: (s) => render(s, 0.44, null, GROUND) },
  { file: "../nexiq.icon/Assets/mark.png", size: 1024, run: (s) => render(s, 0.4, null, INK) },
];

// `--only <file>` regenerates one output, e.g. the iOS layer without redrawing
// every Android asset (the full run takes minutes).
const only = process.argv.includes("--only") ? process.argv[process.argv.indexOf("--only") + 1] : null;

for (const { file, size, run } of OUTPUTS.filter((output) => !only || output.file === only)) {
  await writeFile(join(OUT_DIR, file), encodePng(run(size), size));
  console.log(`wrote ${OUT_DIR}/${file}  ${size}x${size}`);
}
