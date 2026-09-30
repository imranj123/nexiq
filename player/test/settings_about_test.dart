import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';
import 'package:nexiq_player/models/player_state.dart';
import 'package:nexiq_player/screens/settings_screen.dart';
import 'package:nexiq_player/services/daemon.dart';

// Settings > General had the name, region and language only: nothing said
// what the box is, what it runs, or its storage and network.
void main() {
  testWidgets('General > About lists the box', (tester) async {
    tester.view.physicalSize = const Size(1920, 1080);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.reset);
    final state = PlayerState.fromJson(const {
      'device_id': 'jqn5pp5yww2rvq357s6m',
      'about': {
        'model': 'Raspberry Pi 3 Model B Plus Rev 1.3',
        'os_version': '0.0.9',
        'wifi': {'ssid': 'SLT-Fiber-2.4G', 'signal': 78, 'ip': '192.168.1.8'},
      },
    });
    final daemon =
        DaemonService(client: MockClient((_) async => http.Response('', 204)));
    daemon.state.value = state;
    await tester.pumpWidget(MaterialApp(
      home: SettingsScreen(daemon: daemon, state: state, onClose: () {}),
    ));
    await tester.pumpAndSettle();
    await tester.tap(find.text('General'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('About'));
    await tester.pumpAndSettle();
    expect(find.text('Model · Raspberry Pi 3 Model B Plus Rev 1.3'),
        findsOneWidget);
    expect(find.text('NEXIQ OS · 0.0.9'), findsOneWidget);
    expect(find.text('Wi-Fi · SLT-Fiber-2.4G · 78%'), findsOneWidget);
    expect(find.text('Bluetooth · Not available'), findsOneWidget);
    expect(find.text('Device ID · jqn5pp5yww2rvq357s6m'), findsOneWidget);
    await tester.sendKeyEvent(LogicalKeyboardKey.escape);
    await tester.pumpAndSettle();
    expect(find.text('About'), findsOneWidget, reason: 'back on General');
  });
}
