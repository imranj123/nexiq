// Compiles lib/main.dart, and with it every plugin the app registers. The
// widget tests never import main, so a dependency that doesn't build on the
// image's Flutter (flutterpi_gstreamer_video_player 0.2.0 on 3.29.2, which
// uses an @internal that version lacks) otherwise only shows hours into an OS
// image build.
import 'package:flutter_test/flutter_test.dart';
import 'package:nexiq_player/main.dart' as app;

void main() {
  test('the app entry point compiles', () {
    expect(app.main, isNotNull);
  });
}
