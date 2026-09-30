import 'package:flutter_test/flutter_test.dart';
import 'package:nexiq_player/services/frame_stats.dart';

Duration ms(double v) => Duration(microseconds: (v * 1000).round());

void main() {
  test('nothing to report without frames', () {
    expect(FrameStats.of([], []), isNull);
    expect(FrameStats.of([ms(1)], []), isNull);
  });

  test('medians, 90th percentiles and jank over the budget', () {
    // Ten frames: raster 1..10 ms, except two that miss 16.7 ms.
    final build = [for (var i = 1; i <= 10; i++) ms(i / 2)];
    final raster = [
      for (var i = 1; i <= 8; i++) ms(i.toDouble()),
      ms(20),
      ms(30)
    ];
    final s = FrameStats.of(build, raster)!;
    expect(s.frames, 10);
    expect(s.buildP50, ms(3)); // index round(4.5) = 5 of 0.5..5.0
    expect(s.rasterP90, ms(20)); // index round(8.1) = 8
    expect(s.janky, 2);
    expect(s.toString(), contains('jank 2 (20%)'));
  });

  test('a frame counts once when both threads miss', () {
    final s = FrameStats.of([ms(20), ms(1)], [ms(20), ms(1)])!;
    expect(s.janky, 1);
  });
}
