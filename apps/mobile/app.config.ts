import type { ConfigContext, ExpoConfig } from "expo/config";

// One app, three installs. `APP_ENV` picks which (eas.json sets it per build
// profile; a local `npx expo start` is development), and each gets its own
// bundle id and name, so all three sit side by side on one phone. The rest
// of the config is app.json.

type AppEnv = "development" | "testing" | "preview" | "production";

interface Flavour {
  name: string;
  /** Appended to app.nexiq.mobile. */
  idSuffix: string;
  cloudUrl: string;
}

const FLAVOURS: Record<AppEnv, Flavour> = {
  development: { name: "NEXIQ Dev", idSuffix: ".dev", cloudUrl: "http://127.0.0.1:8787" },
  testing: { name: "NEXIQ Test", idSuffix: ".test", cloudUrl: "http://192.168.1.3:8787" },
  preview: { name: "NEXIQ Preview", idSuffix: ".preview", cloudUrl: "https://api.staging.nexiq.app" },
  production: { name: "NEXIQ", idSuffix: "", cloudUrl: "https://api.nexiqcloud.com" },
};

function appEnv(): AppEnv {
  const env = process.env.APP_ENV ?? "development";
  if (!(env in FLAVOURS)) {
    throw new Error(`APP_ENV must be development, testing, preview or production, not "${env}"`);
  }
  return env as AppEnv;
}

export default ({ config }: ConfigContext): ExpoConfig => {
  const env = appEnv();
  const flavour = FLAVOURS[env];
  const id = `app.nexiq.mobile${flavour.idSuffix}`;
  // Development points at a local cloud, which a phone reaches by address.
  const cloudUrl = ((env === "development" || env === "testing") && process.env.NEXIQ_CLOUD_URL) || flavour.cloudUrl;
  const projectId = process.env.EAS_PROJECT_ID;
  const dev = env === "development";
  const local = dev || env === "testing";

  return {
    ...config,
    name: flavour.name,
    slug: config.slug ?? "nexiq",
    // Development builds answer nexiq-dev:// too, and the CLI opens the
    // longest scheme, so `expo run` launches this install, not another
    // NEXIQ app on the phone that also claims nexiq:// (the TV's QR code).
    scheme: dev ? ["nexiq-dev", "nexiq"] : env === "testing" ? ["nexiq-test", "nexiq"] : config.scheme,
    // A release build takes its version from the mobile-v* tag (mobile.yml).
    version: process.env.APP_VERSION || config.version,
    // Updates reach only binaries built from the same native code.
    runtimeVersion: { policy: "fingerprint" },
    updates:
      projectId && !local
        ? { url: `https://u.expo.dev/${projectId}`, checkAutomatically: "ON_LOAD", fallbackToCacheTimeout: 0 }
        : { enabled: false },
    ios: {
      ...config.ios,
      bundleIdentifier: id,
      privacyManifests: {
        NSPrivacyTracking: false,
        NSPrivacyTrackingDomains: [],
        // Why the app and its libraries call Apple's required-reason APIs.
        NSPrivacyAccessedAPITypes: [
          { NSPrivacyAccessedAPIType: "NSPrivacyAccessedAPICategoryUserDefaults", NSPrivacyAccessedAPITypeReasons: ["CA92.1"] },
          { NSPrivacyAccessedAPIType: "NSPrivacyAccessedAPICategoryFileTimestamp", NSPrivacyAccessedAPITypeReasons: ["C617.1"] },
          { NSPrivacyAccessedAPIType: "NSPrivacyAccessedAPICategorySystemBootTime", NSPrivacyAccessedAPITypeReasons: ["35F9.1"] },
          { NSPrivacyAccessedAPIType: "NSPrivacyAccessedAPICategoryDiskSpace", NSPrivacyAccessedAPITypeReasons: ["E174.1"] },
        ],
        NSPrivacyCollectedDataTypes: [
          collected("NSPrivacyCollectedDataTypeEmailAddress", true),
          collected("NSPrivacyCollectedDataTypeName", true),
          // Crash reports (Sentry), not tied to the account.
          collected("NSPrivacyCollectedDataTypeCrashData", false),
          collected("NSPrivacyCollectedDataTypePerformanceData", false),
        ],
      },
    },
    android: { ...config.android, package: id, ...(env === "testing" ? { versionCode: 20261115 } : {}) },
    plugins: [
      ...(config.plugins ?? []).map((p) =>
        p === "./modules/nexiq-wifi/app.plugin.js" ? ([p, { cleartextEverywhere: local }] as [string, object]) : p,
      ),
      // Uploads source maps from builds (SENTRY_AUTH_TOKEN). Without an
      // organization and project, crashes are still reported, unsymbolicated.
      ...(process.env.SENTRY_ORG && process.env.SENTRY_PROJECT
        ? [["@sentry/react-native/expo", { organization: process.env.SENTRY_ORG, project: process.env.SENTRY_PROJECT }] as [string, object]]
        : []),
    ],
    extra: {
      ...config.extra,
      appEnv: env,
      cloudApiUrl: cloudUrl,
      sentryDsn: process.env.SENTRY_DSN ?? "",
      ...(projectId ? { eas: { projectId } } : {}),
    },
  };
};

function collected(type: string, linked: boolean) {
  return {
    NSPrivacyCollectedDataType: type,
    NSPrivacyCollectedDataTypeLinked: linked,
    NSPrivacyCollectedDataTypeTracking: false,
    NSPrivacyCollectedDataTypePurposes: ["NSPrivacyCollectedDataTypePurposeAppFunctionality"],
  };
}
