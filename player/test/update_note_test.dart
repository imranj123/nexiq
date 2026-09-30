import 'package:flutter_test/flutter_test.dart';
import 'package:nexiq_player/models/ota_state.dart';
import 'package:nexiq_player/screens/settings_screen.dart';

// The TV only knows an update once the cloud offers one, so with none offered
// it said "System up to date" while a newer version sat in the cloud.
void main() {
  test('with nothing offered it says where updates come from', () {
    for (final ota in [null, const OtaStatus(phase: 'idle')]) {
      final note = updateNote(ota, unreachable: false);
      expect(note, isNot(contains('up to date')));
      expect(note, contains('NEXIQ app'));
    }
  });

  test('an offer, a running update and a failed one read as sentences', () {
    expect(
        updateNote(const OtaStatus(phase: 'offered', version: '0.0.3'),
            unreachable: false),
        'Version 0.0.3 is available.');
    expect(
        updateNote(const OtaStatus(phase: 'downloading'), unreachable: false),
        'Downloading the update…');
    expect(
        updateNote(const OtaStatus(phase: 'reboot_pending'),
            unreachable: false),
        'Restarting to finish the update.');
    expect(updateNote(const OtaStatus(phase: 'failed'), unreachable: false),
        "The last update didn't install. Try again from the NEXIQ app.");
    expect(updateNote(null, unreachable: true), 'Can’t reach this Nexiq Box.');
  });
}
