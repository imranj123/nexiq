import assert from "node:assert/strict";
import { createRequire } from "node:module";
import { test } from "node:test";

const require = createRequire(import.meta.url);
const { networkSecurityConfig } = require("../../modules/nexiq-wifi/app.plugin.js");

test("store builds allow plain HTTP to the setup address only", () => {
  const xml = networkSecurityConfig(false);
  assert.match(xml, /<base-config cleartextTrafficPermitted="false"/);
  assert.match(xml, /<domain-config cleartextTrafficPermitted="true">\s*<domain includeSubdomains="false">192\.168\.4\.1<\/domain>/);
});

test("development builds reach Metro over plain HTTP", () => {
  assert.match(networkSecurityConfig(true), /<base-config cleartextTrafficPermitted="true"/);
});
