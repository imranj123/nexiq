// Reads the boot screen's hand-off file (see readSplashHandoff). dart:io is
// unavailable on the web, where the player runs only as a desktop preview
// (player/tool/preview-web.sh) and there is no nexiq-splash to hand over.
export 'splash_handoff_io.dart'
    if (dart.library.js_interop) 'splash_handoff_web.dart';
