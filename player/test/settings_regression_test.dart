import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nexiq_player/models/player_state.dart';
import 'package:nexiq_player/screens/settings_screen.dart';
import 'package:nexiq_player/services/daemon.dart';
import 'package:nexiq_player/services/remote_keys.dart';

class _SettingsDaemon extends DaemonService {
  bool fail = false;
  Completer<void>? pending;
  int saves = 0;
  int reboots = 0;

  Future<void> _response() {
    if (fail) return Future.error(DaemonException('daemon unavailable'));
    return pending?.future ?? Future.value();
  }

  @override
  Future<void> postSetup({
    String? region,
    String? language,
    String? name,
    bool? done,
  }) {
    saves++;
    return _response();
  }

  @override
  Future<void> postPower(String action) {
    reboots++;
    return _response();
  }
}

Future<void> _start(WidgetTester tester, _SettingsDaemon daemon) async {
  tester.view.physicalSize = const Size(1920, 1080);
  tester.view.devicePixelRatio = 1;
  addTearDown(tester.view.resetPhysicalSize);
  addTearDown(tester.view.resetDevicePixelRatio);
  final state = PlayerState.fromJson(const {'name': 'Lobby'});
  daemon.state.value = state;
  await tester.pumpWidget(MaterialApp(
    home: SettingsScreen(daemon: daemon, state: state, onClose: () {}),
  ));
  await tester.pump(const Duration(milliseconds: 600));
}

Future<void> _tap(WidgetTester tester, String label) async {
  await tester.tap(find.text(label));
  await tester.pump();
  await tester.pump(const Duration(milliseconds: 600));
}

Future<void> _openName(WidgetTester tester) async {
  await _tap(tester, 'General');
  await _tap(tester, 'Name · Lobby');
  await tester.enterText(find.byType(TextField), 'Front display');
  await tester.pump();
}

Future<void> _finish(WidgetTester tester, _SettingsDaemon daemon) async {
  await tester.pumpWidget(const SizedBox());
  if (daemon.pending != null && !daemon.pending!.isCompleted) {
    daemon.pending!.complete();
  }
  await tester.pump();
  daemon.dispose();
}

void main() {
  testWidgets('failed settings save explains the failure and offers retry',
      (tester) async {
    final daemon = _SettingsDaemon()..fail = true;
    await _start(tester, daemon);
    try {
      await _openName(tester);
      await _tap(tester, 'Save');
      expect(daemon.saves, 1);
      expect(find.text('Retry'), findsOneWidget,
          reason: 'a failed save needs an explicit retry action');
      expect(find.byType(TextField), findsOneWidget,
          reason: 'the failed save must preserve the entered name');
      expect(tester.widget<TextField>(find.byType(TextField)).controller!.text,
          'Front display');
    } finally {
      await _finish(tester, daemon);
    }
  });

  testWidgets('failed restart explains the failure and offers retry',
      (tester) async {
    final daemon = _SettingsDaemon()..fail = true;
    await _start(tester, daemon);
    try {
      await _tap(tester, 'System');
      await _tap(tester, 'Restart');
      expect(daemon.reboots, 1);
      expect(find.text('Retry'), findsOneWidget,
          reason: 'a failed restart must not silently leave the same menu');
    } finally {
      await _finish(tester, daemon);
    }
  });

  testWidgets('settings save ignores duplicate activation while pending',
      (tester) async {
    final daemon = _SettingsDaemon()..pending = Completer<void>();
    await _start(tester, daemon);
    try {
      await _openName(tester);
      await tester.tap(find.text('Save'));
      await tester.pump();
      pressRemoteKey('ok');
      await tester.pump();
      expect(daemon.saves, 1,
          reason: 'rapid tap and remote OK must submit the name only once');
    } finally {
      await _finish(tester, daemon);
    }
  });

  testWidgets('restart ignores duplicate activation while pending',
      (tester) async {
    final daemon = _SettingsDaemon()..pending = Completer<void>();
    await _start(tester, daemon);
    try {
      await _tap(tester, 'System');
      await tester.tap(find.text('Restart'));
      await tester.pump();
      pressRemoteKey('ok');
      await tester.pump();
      expect(daemon.reboots, 1,
          reason: 'rapid tap and remote OK must request one restart');
    } finally {
      await _finish(tester, daemon);
    }
  });

  testWidgets('Back from a settings subsection restores its parent row focus',
      (tester) async {
    final daemon = _SettingsDaemon();
    await _start(tester, daemon);
    try {
      await _tap(tester, 'System');
      pressRemoteKey('back');
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 600));
      pressRemoteKey('ok');
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 600));
      expect(find.text('Check for Update'), findsOneWidget,
          reason: 'OK after returning must reopen System, the selected row');
    } finally {
      await _finish(tester, daemon);
    }
  });
}
