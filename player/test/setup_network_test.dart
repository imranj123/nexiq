import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nexiq_player/models/player_state.dart';
import 'package:nexiq_player/screens/setup_screen.dart';
import 'package:nexiq_player/services/daemon.dart';
import 'package:nexiq_player/widgets/qr_mark.dart';

const setupState = PlayerState(
  deviceId: 'k5xq2m7a4bz3cdefgh2j',
  name: 'NEXIQ Display',
  setupComplete: false,
  claimed: false,
  cloudOnline: false,
  region: 'GB',
  language: 'en_GB',
  setup: SetupNetwork(
    ssid: 'NEXIQ-GH2J',
    psk: 'K7M2QX9D4TRA',
    pin: '482910',
    url:
        'nexiq://setup?device=k5xq2m7a4bz3cdefgh2j&pin=482910&psk=K7M2QX9D4TRA&ssid=NEXIQ-GH2J',
  ),
);

Future<DaemonService> pumpSetup(WidgetTester tester, PlayerState state) async {
  tester.view.physicalSize = const Size(1920, 1080);
  tester.view.devicePixelRatio = 1;
  addTearDown(tester.view.reset);
  final daemon = DaemonService(baseUrl: 'http://127.0.0.1:9');
  daemon.state.value = state;
  await tester.pumpWidget(MaterialApp(
    debugShowCheckedModeBanner: false,
    home: SetupScreen(daemon: daemon, initialState: state, onComplete: () {}),
  ));
  await tester.pump();
  // "Set Up with Device" is the first choice on the first screen.
  await tester.sendKeyEvent(LogicalKeyboardKey.enter);
  await tester.pumpAndSettle();
  return daemon;
}

void main() {
  testWidgets('device setup shows the setup network, its PIN and a QR code',
      (tester) async {
    await pumpSetup(tester, setupState);
    expect(find.text('Set Up with Your Phone'), findsOneWidget);
    expect(find.text('NEXIQ-GH2J'), findsOneWidget);
    expect(find.text('K7M2QX9D4TRA'), findsOneWidget);
    expect(find.text('482910'), findsOneWidget);
    expect(find.byType(QrMark), findsOneWidget);
    await expectLater(find.byType(SetupScreen),
        matchesGoldenFile('goldens/setup_network.png'));
  });

  testWidgets('a screen already online skips the setup network',
      (tester) async {
    const online = PlayerState(
      deviceId: 'dev',
      name: 'NEXIQ Display',
      setupComplete: false,
      claimed: false,
      cloudOnline: true,
      networkSsid: 'Venue',
      region: 'GB',
      language: 'en_GB',
    );
    await pumpSetup(tester, online);
    expect(find.text('This Display Is Online'), findsOneWidget);
    expect(find.byType(QrMark), findsNothing);
  });

  testWidgets('the TV follows the daemon without polling', (tester) async {
    final daemon = await pumpSetup(tester, setupState);
    daemon.state.value = const PlayerState(
      deviceId: 'dev',
      name: 'NEXIQ Display',
      setupComplete: false,
      claimed: false,
      cloudOnline: true,
      networkSsid: 'Venue',
      region: 'GB',
      language: 'en_GB',
    );
    await tester.pumpAndSettle();
    expect(find.text('This Display Is Online'), findsOneWidget);
  });
}
