import 'package:flutter_test/flutter_test.dart';
import 'package:nexiq_player/models/player_state.dart';

void main() {
  final now = DateTime.utc(2026, 10, 4, 12);

  PlayerState withUntil(Object? until) =>
      PlayerState.fromJson({'device_id': 'dev', 'identify_until': until});

  test('identify shows until identify_until', () {
    final state =
        withUntil(now.add(const Duration(seconds: 30)).toIso8601String());
    expect(state.identifying(now), isTrue);
    expect(state.identifying(now.add(const Duration(seconds: 30))), isFalse);
  });

  test('a past identify_until shows nothing', () {
    final state =
        withUntil(now.subtract(const Duration(seconds: 5)).toIso8601String());
    expect(state.identifying(now), isFalse);
  });

  test('a missing or malformed identify_until shows nothing', () {
    for (final raw in [null, '', 'soon', 30]) {
      expect(withUntil(raw).identifyUntil, isNull, reason: '$raw');
    }
  });
}
