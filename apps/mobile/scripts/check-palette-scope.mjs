#!/usr/bin/env node
// Fails if any palette role is read at module scope.
//
//   node scripts/check-palette-scope.mjs
//
// Material You follows the wallpaper, so `palette` can change while the app is
// running (see `refreshPalette` in src/theme/material.android.ts). A module body
// runs once at import, so a colour captured there — `const C = palette.x`, or a
// `StyleSheet.create` entry — keeps whatever it was at app start and survives
// every re-render and remount. The symptom is a screen that half-changes: the
// bar stays on the old accent while the content follows the new one.
//
// TypeScript cannot see this, which is why it is a check rather than a type.

import { readdirSync, readFileSync, statSync } from "node:fs";
import { join } from "node:path";

const ROOT = "src";

/** Files with an `.android` sibling never run on Android, where the palette is
 *  the static baseline — nothing there can go stale. */
function isShadowedFallback(path) {
  const match = path.match(/^(.*)\.(ts|tsx)$/);
  if (!match || path.includes(".android.")) return false;
  try {
    statSync(`${match[1]}.android.${match[2]}`);
    return true;
  } catch {
    return false;
  }
}

function* walk(dir) {
  for (const entry of readdirSync(dir, { withFileTypes: true })) {
    const path = join(dir, entry.name).replaceAll("\\", "/");
    if (entry.isDirectory()) yield* walk(path);
    else if (/\.tsx?$/.test(path)) yield path;
  }
}

const offences = [];

for (const path of walk(ROOT)) {
  if (isShadowedFallback(path)) continue;
  const lines = readFileSync(path, "utf8").split("\n");
  let depth = 0;
  let declaredAt = null;

  lines.forEach((line, index) => {
    if (depth === 0 && /^(export\s+)?(const|let|var)\s/.test(line)) {
      declaredAt = index;
    }
    if (declaredAt !== null && line.includes("palette.")) {
      // An arrow or function initialiser is a component, not a snapshot — its
      // reads run per render.
      const head = lines.slice(declaredAt, index + 1).join("\n");
      if (!head.includes("=>") && !head.includes("function")) {
        offences.push({ path, line: index + 1, text: line.trim() });
      }
    }
    for (const char of line) {
      if ("{([".includes(char)) depth++;
      else if ("})]".includes(char)) depth--;
    }
    if (depth <= 0) {
      depth = 0;
      declaredAt = null;
    }
  });
}

if (offences.length === 0) {
  console.log("palette scope: ok — every role is read at render time");
  process.exit(0);
}

console.error("Palette roles read at module scope (they freeze at app start):\n");
for (const { path, line, text } of offences) {
  console.error(`  ${path}:${line}\n    ${text}`);
}
console.error(
  `\n${offences.length} to fix. Move each read inside the component, or into a` +
    ` function called from one.`,
);
process.exit(1);
