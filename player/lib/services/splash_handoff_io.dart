import 'dart:io';

/// The file's contents, or null if it cannot be read.
String? readHandoffFile(String path) {
  try {
    return File(path).readAsStringSync();
  } catch (_) {
    return null;
  }
}

/// Ends the boot screen: nexiq-splash saves its bar's position and exits.
/// Called once the player's first frame is on screen, so the display is
/// never left without a picture. Without nexiq-splash (not the appliance, or
/// it already ended) nothing happens.
Future<void> endBootSplash({String tool = '/usr/bin/nexiq-splash'}) async {
  if (!File(tool).existsSync()) return;
  try {
    await Process.run(tool, const ['--send', 'handoff']);
  } catch (_) {
    // The boot screen isn't worth failing over: the player draws on top.
  }
}
