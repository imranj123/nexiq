import assert from "node:assert/strict";
import { test } from "node:test";
import { prereleases } from "../prerelease.mjs";

test("finds direct dependencies that resolve to a prerelease", () => {
  const pkg = {
    dependencies: { expo: "~58.0.0-preview.7", react: "19.2.0", "react-native": "0.88.0-rc.1" },
    devDependencies: { jest: "^30.0.0" },
  };
  const lock = {
    packages: {
      "node_modules/expo": { version: "58.0.0-preview.7" },
      "node_modules/react": { version: "19.2.0" },
      "node_modules/react-native": { version: "0.88.0-rc.1" },
      "node_modules/jest": { version: "30.1.0" },
      // A transitive prerelease isn't ours to hold a release for.
      "node_modules/some-dep": { version: "1.0.0-beta.1" },
    },
  };
  assert.deepEqual(prereleases(pkg, lock), [
    { name: "expo", version: "58.0.0-preview.7" },
    { name: "react-native", version: "0.88.0-rc.1" },
  ]);
});

test("passes when everything is final", () => {
  assert.deepEqual(
    prereleases({ dependencies: { expo: "~58.0.3" } }, { packages: { "node_modules/expo": { version: "58.0.3" } } }),
    [],
  );
});
