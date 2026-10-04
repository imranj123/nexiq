#!/usr/bin/env node
// Fetch Material Symbols and write them as Android vector drawables into
// assets/icons/, ready for `@expo/ui`'s Compose `Icon`.
//
//   node scripts/add-icon.mjs add close wifi_off
//   node scripts/add-icon.mjs monitor --fill      # filled variant -> monitor_fill.xml
//
// Two things make this necessary rather than just downloading the SVG:
//
//  1. Material Symbols use a `0 -960 960 960` viewBox. Android vector drawables
//     have no negative viewport origin, and @expo/ui's XML parser ignores
//     <group> transforms, so the Y translation is baked into the path data.
//  2. That parser also requires an explicit `android:fillColor` — without it a
//     path is parsed with no fill and renders as nothing.

import { mkdir, writeFile } from "node:fs/promises";
import { join } from "node:path";

const BASE =
  "https://raw.githubusercontent.com/google/material-design-icons/master/symbols/web";
const OUT_DIR = "assets/icons";

const PARAMS = { M: 2, L: 2, T: 2, H: 1, V: 1, C: 6, S: 4, Q: 4, A: 7, Z: 0 };
/** Which parameter indices of each command are Y coordinates. */
const Y_INDEXES = { M: [1], L: [1], T: [1], H: [], V: [0], C: [1, 3, 5], S: [1, 3], Q: [1, 3], A: [6], Z: [] };

function tokenize(pathData) {
  const tokens = [];
  const pattern = /([MmLlHhVvCcSsQqTtAaZz])|(-?(?:\d*\.\d+|\d+)(?:[eE][-+]?\d+)?)/g;
  let match;
  while ((match = pattern.exec(pathData)) !== null) {
    tokens.push(match[1] ? { cmd: match[1] } : { num: parseFloat(match[2]) });
  }
  return tokens;
}

/** Shifts every absolute Y coordinate by `dy`, leaving relative ones alone. */
function translateY(pathData, dy) {
  const tokens = tokenize(pathData);
  const parts = [];
  let i = 0;
  let cmd = null;
  let isFirstCommand = true;
  let firstMoveIsAbsolute = false;

  while (i < tokens.length) {
    if (tokens[i].cmd) {
      cmd = tokens[i].cmd;
      i++;
      parts.push(cmd);
      // The SVG spec treats the INITIAL moveto as absolute even when written
      // lowercase, so its coordinates translate like an uppercase M.
      if (isFirstCommand) {
        firstMoveIsAbsolute = cmd === "m";
        isFirstCommand = false;
      }
      if (cmd.toUpperCase() === "Z") continue;
    }
    if (cmd === null) throw new Error("path data began without a command");

    const key = cmd.toUpperCase();
    const count = PARAMS[key];
    const args = [];
    for (let k = 0; k < count; k++) {
      if (!tokens[i] || tokens[i].cmd) throw new Error(`short parameter list for ${cmd}`);
      args.push(tokens[i].num);
      i++;
    }
    if (cmd === key || firstMoveIsAbsolute) for (const y of Y_INDEXES[key]) args[y] += dy;
    firstMoveIsAbsolute = false;
    parts.push(args);

    // Repeated parameter sets continue the same command (after M/m, as L/l).
    while (tokens[i] && !tokens[i].cmd && count > 0) {
      const repeat = [];
      for (let k = 0; k < count; k++) {
        repeat.push(tokens[i].num);
        i++;
      }
      if (cmd === key) for (const y of Y_INDEXES[key === "M" ? "L" : key]) repeat[y] += dy;
      parts.push(repeat);
    }
  }

  let out = "";
  let lastWasCommand = false;
  for (const part of parts) {
    if (typeof part === "string") {
      out += part;
      lastWasCommand = true;
    } else {
      for (const value of part) {
        const text = Number(value.toFixed(3)).toString();
        if (!lastWasCommand && !text.startsWith("-")) out += " ";
        out += text;
        lastWasCommand = false;
      }
    }
  }
  return out;
}

const template = (pathData) => `<?xml version="1.0" encoding="utf-8"?>
<vector xmlns:android="http://schemas.android.com/apk/res/android"
    android:width="24dp"
    android:height="24dp"
    android:viewportWidth="960"
    android:viewportHeight="960">
  <path
      android:fillColor="#FFFFFFFF"
      android:pathData="${pathData}" />
</vector>
`;

const args = process.argv.slice(2);
const filled = args.includes("--fill");
const names = args.filter((arg) => !arg.startsWith("--"));

if (names.length === 0) {
  console.error("usage: node scripts/add-icon.mjs <symbol-name>... [--fill]");
  process.exit(1);
}

await mkdir(OUT_DIR, { recursive: true });

for (const name of names) {
  const file = filled ? `${name}_fill1_24px.svg` : `${name}_24px.svg`;
  const response = await fetch(`${BASE}/${name}/materialsymbolsoutlined/${file}`);
  if (!response.ok) {
    console.error(`${name}: not found (HTTP ${response.status})`);
    process.exitCode = 1;
    continue;
  }

  const svg = await response.text();
  const viewBox = svg.match(/viewBox="([^"]+)"/)?.[1]?.split(/[\s,]+/).map(Number);
  if (!viewBox || viewBox[1] !== -960) {
    console.error(`${name}: unexpected viewBox ${viewBox?.join(" ")}`);
    process.exitCode = 1;
    continue;
  }

  const pathData = svg.match(/<path[^>]*\sd="([^"]+)"/)?.[1];
  if (!pathData) {
    console.error(`${name}: no path found`);
    process.exitCode = 1;
    continue;
  }

  const outName = filled ? `${name}_fill.xml` : `${name}.xml`;
  await writeFile(join(OUT_DIR, outName), template(translateY(pathData, 960)));
  console.log(`wrote ${OUT_DIR}/${outName}`);
}
