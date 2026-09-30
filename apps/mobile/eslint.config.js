// https://docs.expo.dev/guides/using-eslint/
const { defineConfig } = require("eslint/config");
const expoConfig = require("eslint-config-expo/flat");
const globals = require("globals");

module.exports = defineConfig([
  expoConfig,
  {
    ignores: [
      "dist/*",
      "android/*",
      "ios/*",
      "modules/*/android/**",
      "modules/*/ios/**",
      ".expo/*",
      // Generated from protocol/cloud-openapi.yaml (npm run gen:api in apps/admin).
      "src/lib/api/schema.gen.ts",
    ],
  },
  {
    // Build scripts run under Node, not React Native.
    files: ["scripts/**/*.{js,mjs,cjs}"],
    languageOptions: { globals: globals.node },
  },
  {
    // React Compiler diagnostics. With `reactCompiler` enabled a violation
    // makes the compiler skip that component (no automatic memoisation); it
    // does not change behaviour. The existing findings are worked off in the
    // mobile production pass (P11); until then they warn so new code is seen.
    files: ["src/**/*.{ts,tsx}"],
    rules: {
      "react-hooks/set-state-in-effect": "warn",
      "react-hooks/refs": "warn",
      "react-hooks/purity": "warn",
    },
  },
]);
