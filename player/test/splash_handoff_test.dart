import 'dart:io';

import 'package:flutter_test/flutter_test.dart';
import 'package:nexiq_player/services/splash_handoff_io.dart';

void main() {
  test('ends the boot screen by telling nexiq-splash to hand over', () async {
    final dir = Directory.systemTemp.createTempSync('splash');
    addTearDown(() => dir.deleteSync(recursive: true));
    final args = File('${dir.path}/args');
    final tool = File('${dir.path}/nexiq-splash')
      ..writeAsStringSync('#!/bin/sh\necho "\$@" > ${args.path}\n');
    await Process.run('chmod', ['+x', tool.path]);

    await endBootSplash(tool: tool.path);

    expect(args.readAsStringSync().trim(), '--send handoff');
  });

  test('does nothing without nexiq-splash', () async {
    await endBootSplash(tool: '/nonexistent/nexiq-splash');
  });
}
