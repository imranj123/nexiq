// Config plugin for nexiq-ble (ADR 0018).
//
// iOS: Bluetooth's usage string; the bluetooth-central background mode, so
// the scan for new screens keeps running when the app isn't in front; and
// AccessorySetupKit's keys, so iOS 18 draws the system card for the setup
// service.
// Android: the permissions come from the module's own manifest.
const { withInfoPlist } = require("expo/config-plugins");

const SETUP_SERVICE = "67FB0001-9609-41CE-8011-B56DD681FC4F";
const BLUETOOTH =
  "NEXIQ uses Bluetooth to set up screens near you, and to tell you when a new one is ready.";

function withNexiqBle(config) {
  return withInfoPlist(config, (c) => {
    const p = c.modResults;
    p.NSBluetoothAlwaysUsageDescription = p.NSBluetoothAlwaysUsageDescription || BLUETOOTH;
    p.UIBackgroundModes = Array.from(new Set([...(p.UIBackgroundModes || []), "bluetooth-central"]));
    p.NSAccessorySetupKitSupports = Array.from(new Set([...(p.NSAccessorySetupKitSupports || []), "Bluetooth"]));
    p.NSAccessorySetupBluetoothServices = Array.from(
      new Set([...(p.NSAccessorySetupBluetoothServices || []), SETUP_SERVICE]),
    );
    return c;
  });
}

module.exports = withNexiqBle;
