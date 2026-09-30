#!/usr/bin/env node
// Fails while any direct dependency resolves to a prerelease.
//
//   node scripts/check-prerelease.mjs
//
// The app is on the Expo SDK 58 preview (React Native 0.88 rc), which is fine
// for development and preview builds but not for the stores. The release
// workflows run this before a production build or update, so nothing built
// on a preview ships until SDK 58 is final (docs/runbooks/mobile-release.md).

import { readFileSync } from "node:fs";
import { join } from "node:path";
import { prereleases } from "./prerelease.mjs";

const root = join(import.meta.dirname, "..");
const read = (f) => JSON.parse(readFileSync(join(root, f), "utf8"));
const found = prereleases(read("package.json"), read("package-lock.json"));

if (found.length > 0) {
  console.error("Production builds need final releases. These dependencies are prereleases:");
  for (const { name, version } of found) console.error(`  ${name}@${version}`);
  process.exit(1);
}
console.log("prerelease check: ok — every direct dependency is a final release");
