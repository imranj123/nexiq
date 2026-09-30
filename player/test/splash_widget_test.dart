import 'dart:io';

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nexiq_player/widgets/splash_widget.dart';

Widget _splash({bool complete = false, VoidCallback? onFinished}) =>
    Directionality(
      textDirection: TextDirection.ltr,
      child: SplashWidget(complete: complete, onFinished: onFinished),
    );

/// A Ticker measures time between frames, and one `pump(d)` renders a single
/// frame; drive it at display cadence instead.
Future<void> _run(WidgetTester tester, Duration total) async {
  const frame = Duration(milliseconds: 16);
  for (var t = Duration.zero; t < total; t += frame) {
    await tester.pump(frame);
  }
}

void main() {
  testWidgets('never finishes while nexiqd has not answered', (tester) async {
    var finished = 0;
    await tester.pumpWidget(_splash(onFinished: () => finished++));
    // Well past any plausible daemon start-up.
    await _run(tester, const Duration(seconds: 90));
    expect(finished, 0);
  });

  testWidgets('runs to the end and hands off exactly once', (tester) async {
    var finished = 0;
    await tester.pumpWidget(_splash(onFinished: () => finished++));
    await _run(tester, const Duration(seconds: 2));

    await tester
        .pumpWidget(_splash(complete: true, onFinished: () => finished++));
    await _run(tester, const Duration(milliseconds: 300));
    expect(finished, 0, reason: 'bar is still running to 100%');

    await _run(tester, const Duration(milliseconds: 500));
    expect(finished, 1);

    await _run(tester, const Duration(seconds: 2));
    expect(finished, 1, reason: 'handed off once, then stopped');
  });

  testWidgets('can complete immediately', (tester) async {
    var finished = 0;
    await tester
        .pumpWidget(_splash(complete: true, onFinished: () => finished++));
    await _run(tester, const Duration(milliseconds: 800));
    expect(finished, 1);
  });

  test('continues from the position nexiq-splash handed over', () {
    final dir = Directory.systemTemp.createTempSync('splash');
    final f = File('${dir.path}/progress')..writeAsStringSync('47.50\n');
    expect(readSplashHandoff(path: f.path), closeTo(0.475, 1e-9));
    f.writeAsStringSync('garbage');
    expect(readSplashHandoff(path: f.path), BootSplashLayout.bootFill);
    expect(readSplashHandoff(path: '${dir.path}/missing'),
        BootSplashLayout.bootFill);
    dir.deleteSync(recursive: true);
  });

  testWidgets('holds a hand-off beyond the wait ceiling until complete',
      (tester) async {
    var finished = 0;
    await tester.pumpWidget(Directionality(
      textDirection: TextDirection.ltr,
      child: SplashWidget(startFill: 0.97, onFinished: () => finished++),
    ));
    await _run(tester, const Duration(seconds: 5));
    expect(finished, 0);
  });
}
