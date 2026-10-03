// ESLint flat config. ESLint stays on 9.x until eslint-plugin-jsx-a11y
// supports 10; revisit with the P4 toolchain upgrade.
import js from "@eslint/js";
import jsxA11y from "eslint-plugin-jsx-a11y";
import reactHooks from "eslint-plugin-react-hooks";
import reactRefresh from "eslint-plugin-react-refresh";
import globals from "globals";
import tseslint from "typescript-eslint";

export default tseslint.config(
  { ignores: ["dist", "coverage", "node_modules", "src/api/schema.gen.ts"] },
  {
    files: ["**/*.{ts,tsx}"],
    extends: [
      js.configs.recommended,
      ...tseslint.configs.recommended,
      jsxA11y.flatConfigs.recommended,
    ],
    languageOptions: {
      ecmaVersion: 2022,
      globals: globals.browser,
    },
    plugins: {
      "react-hooks": reactHooks,
      "react-refresh": reactRefresh,
    },
    rules: {
      ...reactHooks.configs.recommended.rules,
      "react-refresh/only-export-components": ["warn", { allowConstantExport: true }],
      "@typescript-eslint/no-unused-vars": [
        "error",
        { argsIgnorePattern: "^_", varsIgnorePattern: "^_" },
      ],
    },
  },
  {
    // Legacy pages and the auth context are replaced wholesale by the P4
    // shadcn/ui rebuild: TanStack Query removes the fetch-in-effect pattern and
    // Radix primitives bring keyboard support. Warn here so new code stays strict.
    files: ["src/pages/**/*.tsx", "src/lib/auth.tsx"],
    rules: {
      "react-hooks/set-state-in-effect": "warn",
      "jsx-a11y/no-autofocus": "warn",
      "jsx-a11y/click-events-have-key-events": "warn",
      "jsx-a11y/no-static-element-interactions": "warn",
      "jsx-a11y/no-noninteractive-element-interactions": "warn",
      "jsx-a11y/label-has-associated-control": "warn",
    },
  },
  {
    // Org console forms still reset local state when a dialog opens; warn only.
    files: ["src/features/org/**/*.tsx"],
    rules: {
      "react-hooks/set-state-in-effect": "warn",
    },
  },
);
