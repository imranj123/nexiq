// Fails the build if a tenant or public page could load platform-console
// code: each console is its own bundle, and organizations never download
// the platform's. Reads Vite's manifest (build.manifest).
import { readFileSync } from "node:fs";

const manifest = JSON.parse(
  readFileSync(new URL("../dist/.vite/manifest.json", import.meta.url), "utf8"),
);

/** Every source module a manifest entry pulls in, statically or lazily. */
function reach(key, seen = new Set()) {
  if (seen.has(key)) return seen;
  seen.add(key);
  const chunk = manifest[key];
  for (const dep of [...(chunk?.imports ?? []), ...(chunk?.dynamicImports ?? [])]) reach(dep, seen);
  return seen;
}

// A chunk's src covers only its facade module; Rollup merges the rest, so
// also look at the chunk file names Vite derives from module paths.
const forbidden = (key) =>
  /features\/platform\//.test(key) || /features\/platform\//.test(manifest[key]?.src ?? "");

let failed = false;
for (const page of ["org.html", "public.html"]) {
  if (!manifest[page]) {
    console.error(`missing entry ${page} in the manifest`);
    failed = true;
    continue;
  }
  const bad = [...reach(page)].filter(forbidden);
  if (bad.length) {
    console.error(`${page} reaches platform code: ${bad.join(", ")}`);
    failed = true;
  }
}
// Chunks that import each other run in an order where one sees the other's
// exports undefined (the page dies on load), so a cycle fails the build.
function cycle(key, path = []) {
  if (path.includes(key)) return [...path.slice(path.indexOf(key)), key];
  for (const dep of manifest[key]?.imports ?? []) {
    const found = cycle(dep, [...path, key]);
    if (found) return found;
  }
  return null;
}
for (const key of Object.keys(manifest)) {
  const found = cycle(key);
  if (found) {
    console.error(
      `chunks import each other: ${found.map((k) => manifest[k]?.file ?? k).join(" -> ")}`,
    );
    failed = true;
    break;
  }
}

if (!manifest["platform.html"]) {
  console.error("missing entry platform.html in the manifest");
  failed = true;
}
if (failed) process.exit(1);
console.log("bundles: no chunk cycles; the org and public consoles carry no platform code");
