import 'package:flutter/foundation.dart';
import 'package:flutter/scheduler.dart';

/// How long one frame may take at 60 Hz.
const Duration frameBudget = Duration(microseconds: 16667);

/// One window of frames: how many, and how long building (UI thread) and
/// rasterizing (GPU thread) took. On the appliance it's the evidence for
/// which screens miss 60 fps, and on which thread.
@immutable
class FrameStats {
  const FrameStats({
    required this.frames,
    required this.buildP50,
    required this.buildP90,
    required this.rasterP50,
    required this.rasterP90,
    required this.janky,
  });

  final int frames;
  final Duration buildP50;
  final Duration buildP90;
  final Duration rasterP50;
  final Duration rasterP90;

  /// Frames whose build or raster ran over [frameBudget].
  final int janky;

  /// Summarizes build and raster durations (the same length, one pair per
  /// frame), or null for none.
  static FrameStats? of(List<Duration> build, List<Duration> raster) {
    if (build.isEmpty || build.length != raster.length) return null;
    final b = [...build]..sort();
    final r = [...raster]..sort();
    var janky = 0;
    for (var i = 0; i < build.length; i++) {
      if (build[i] > frameBudget || raster[i] > frameBudget) janky++;
    }
    return FrameStats(
      frames: build.length,
      buildP50: _pct(b, 50),
      buildP90: _pct(b, 90),
      rasterP50: _pct(r, 50),
      rasterP90: _pct(r, 90),
      janky: janky,
    );
  }

  static Duration _pct(List<Duration> sorted, int p) =>
      sorted[((sorted.length - 1) * p / 100).round()];

  static String _ms(Duration d) => (d.inMicroseconds / 1000).toStringAsFixed(1);

  /// One journal line, e.g.
  /// `frames: 598 build p50 2.1ms p90 4.0ms raster p50 9.8ms p90 21.3ms jank 61 (10%)`.
  @override
  String toString() =>
      'frames: $frames build p50 ${_ms(buildP50)}ms p90 ${_ms(buildP90)}ms '
      'raster p50 ${_ms(rasterP50)}ms p90 ${_ms(rasterP90)}ms '
      'jank $janky (${(janky * 100 / frames).round()}%)';
}

/// Logs a [FrameStats] line every [every] while frames are drawn (a still
/// screen draws none, and logs nothing). Cheap: the engine batches timings.
void logFrameStats({Duration every = const Duration(seconds: 10)}) {
  final build = <Duration>[];
  final raster = <Duration>[];
  var since = DateTime.now();
  SchedulerBinding.instance.addTimingsCallback((List<FrameTiming> timings) {
    for (final t in timings) {
      build.add(t.buildDuration);
      raster.add(t.rasterDuration);
    }
    final now = DateTime.now();
    if (now.difference(since) < every) return;
    since = now;
    final stats = FrameStats.of(build, raster);
    build.clear();
    raster.clear();
    if (stats != null) debugPrint('frame stats: $stats');
  });
}
