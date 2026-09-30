import * as Sentry from "@sentry/react-native";
import Constants from "expo-constants";
import * as Updates from "expo-updates";

/**
 * Starts crash reporting when the build has a DSN (SENTRY_DSN at build time,
 * app.config.ts). Reports carry no personal data: the environment, the
 * release and which over-the-air update was running.
 */
export function startCrashReporting(): void {
  const extra = Constants.expoConfig?.extra ?? {};
  const dsn = typeof extra.sentryDsn === "string" ? extra.sentryDsn : "";
  if (!dsn) return;
  Sentry.init({
    dsn,
    environment: typeof extra.appEnv === "string" ? extra.appEnv : "development",
    sendDefaultPii: false,
    tracesSampleRate: 0.05,
  });
  Sentry.setTag("update_id", Updates.updateId ?? "embedded");
  Sentry.setTag("channel", Updates.channel ?? "none");
}
