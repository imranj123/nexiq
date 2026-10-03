import 'package:flutter_test/flutter_test.dart';
import 'package:nexiq_player/models/player_state.dart';

void main() {
  test('drops expired identify_until from state events', () {
    final past = DateTime.now().subtract(const Duration(seconds: 5)).toUtc();
    final state = PlayerState.fromJson({
      'device_id': 'dev',
      'identify_until': past.toIso8601String(),
    });
    expect(state.identifyUntil, isNull);
    expect(state.identifying(DateTime.now()), isFalse);
  });

  test('keeps future identify_until from state events', () {
    final future = DateTime.now().add(const Duration(seconds: 30)).toUtc();
    final state = PlayerState.fromJson({
      'device_id': 'dev',
      'identify_until': future.toIso8601String(),
    });
    expect(state.identifyUntil, isNotNull);
    expect(state.identifying(DateTime.now()), isTrue);
  });
}
