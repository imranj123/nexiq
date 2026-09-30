const fs = require('fs');
const path = require('path');
const { getSentryExpoConfig } = require('@sentry/react-native/metro');

// Expo's default config, with debug ids in bundles so Sentry matches crash
// reports to their source maps.
const config = getSentryExpoConfig(__dirname);

// `@expo/ui`'s Jetpack Compose `Icon` reads Android vector drawables, which Metro
// does not treat as assets by default.
config.resolver.assetExts.push('xml');

// iOS components live in `src/components/ios/`, mirroring the paths they
// replace — never as `.ios.tsx` files beside the Android/fallback ones. On iOS,
// `@/components/<path>` resolves to `src/components/ios/<path>` when that file
// exists, and to the shared file otherwise. Screens import one path and each
// platform gets its own component; see AGENTS.md, "iOS".
const COMPONENTS = '@/components/';
const IOS_ROOT = path.join(__dirname, 'src/components/ios');
const IOS_CANDIDATES = ['.tsx', '.ts', '/index.tsx', '/index.ts'];

function iosComponent(moduleName) {
  if (!moduleName.startsWith(COMPONENTS)) return null;
  const rest = moduleName.slice(COMPONENTS.length);
  if (rest === 'ios' || rest.startsWith('ios/')) return null;
  const base = path.join(IOS_ROOT, rest);
  return IOS_CANDIDATES.some((suffix) => fs.existsSync(base + suffix)) ? base : null;
}

config.resolver.resolveRequest = (context, moduleName, platform) => {
  const target = platform === 'ios' ? iosComponent(moduleName) : null;
  return context.resolveRequest(context, target ?? moduleName, platform);
};

module.exports = config;
