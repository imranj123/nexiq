#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
export APP_ENV=testing
export NEXIQ_CLOUD_URL="${NEXIQ_CLOUD_URL:-http://192.168.1.3:8787}"
export NEXIQ_ANDROID_KEYSTORE_PROPERTIES="${NEXIQ_ANDROID_KEYSTORE_PROPERTIES:-$HOME/.config/nexiq/mobile-testing/signing.properties}"
[ -f "$NEXIQ_ANDROID_KEYSTORE_PROPERTIES" ] || { echo 'Provide a private testing signing.properties file (see mobile-os1-lan-testing.md).' >&2; exit 1; }
npx patch-package
npx expo prebuild --platform android --no-install
cd android
./gradlew -I ../scripts/testing-signing.gradle :app:assembleRelease -PreactNativeArchitectures=arm64-v8a --max-workers=3
