import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nexiq_player/models/player_state.dart';
import 'package:nexiq_player/screens/setup_screen.dart';
import 'package:nexiq_player/services/daemon.dart';
import 'package:nexiq_player/setup/setup_flow.dart';
import 'package:nexiq_player/widgets/nearby_mark.dart';

PlayerState bleState(BleSetup ble,
        {bool claimed = false, String ssid = '', String org = ''}) =>
    PlayerState(
      deviceId: 'k5xq2m7a4bz3cdefgh2j',
      name: 'NEXIQ Display',
      setupComplete: false,
      claimed: claimed,
      cloudOnline: claimed,
      region: 'GB',
      language: 'en_GB',
      networkSsid: ssid,
      org: org,
      ble: ble,
    );

Future<(DaemonService, List<bool>)> pumpNearby(
    WidgetTester tester, PlayerState state,
    {bool animate = false}) async {
  tester.view.physicalSize = const Size(1920, 1080);
  tester.view.devicePixelRatio = 1;
  addTearDown(tester.view.reset);
  final daemon = DaemonService(baseUrl: 'http://127.0.0.1:9');
  daemon.state.value = state;
  final completed = <bool>[];
  await tester.pumpWidget(MaterialApp(
    debugShowCheckedModeBanner: false,
    home: SetupScreen(
      daemon: daemon,
      initialState: state,
      onComplete: () => completed.add(true),
      animate: animate,
    ),
  ));
  // An animating screen never settles.
  animate
      ? await tester.pump(const Duration(seconds: 1))
      : await tester.pumpAndSettle();
  return (daemon, completed);
}

void main() {
  test('Bluetooth setup is one step: the phone does the rest', () {
    expect(setupSteps(SetupPath.ble), [SetupStep.nearby]);
  });

  test('the ble block parses, and is absent without Bluetooth', () {
    final s = PlayerState.fromJson({
      'ble': {'phase': 'confirm', 'code': '0427', 'phone': "Ada's iPhone"},
    });
    expect(s.ble?.phase, 'confirm');
    expect(s.ble?.code, '0427');
    expect(PlayerState.fromJson({}).ble, isNull);
    expect(
        PlayerState.fromJson({
          'ble': {'code': '1'}
        }).ble,
        isNull);
  });

  testWidgets('a new screen asks for a phone to come close', (tester) async {
    await pumpNearby(tester, bleState(const BleSetup(phase: 'advertising')));
    expect(find.text('Bring Your Phone Close'), findsOneWidget);
    expect(find.text('NEXIQ-GH2J'), findsOneWidget);
    expect(find.text('Set Up Another Way'), findsOneWidget);
  });

  testWidgets('the code to match shows while a phone confirms', (tester) async {
    final (daemon, _) = await pumpNearby(
        tester, bleState(const BleSetup(phase: 'advertising')));
    daemon.state.value = bleState(
        const BleSetup(phase: 'confirm', code: '0427', phone: "Ada's iPhone"));
    await tester.pumpAndSettle();
    expect(find.text("Does Ada's iPhone Show This Code?"), findsOneWidget);
    expect(find.byKey(const Key('ble-code')), findsOneWidget);
    expect(find.text('0427'), findsOneWidget);
  });

  testWidgets('once the phone has claimed it, setup finishes on its own',
      (tester) async {
    final (daemon, completed) = await pumpNearby(tester,
        bleState(const BleSetup(phase: 'authorized', phone: "Ada's iPhone")));
    expect(find.text("Setting Up with Ada's iPhone"), findsOneWidget);
    daemon.state.value = bleState(const BleSetup(phase: 'authorized'),
        claimed: true, ssid: 'Venue-WiFi', org: 'Acme');
    await tester.pump();
    expect(find.text('All Set'), findsOneWidget);
    expect(find.text('This display is now part of Acme.'), findsOneWidget);
    // It waits a beat on All Set; then the daemon's save fails (no daemon
    // here), so nothing completes, but it tried.
    await tester.pump(const Duration(seconds: 3));
    expect(completed, isEmpty);
  });

  testWidgets('the mark keeps moving while the phone sets the screen up',
      (tester) async {
    // It used to freeze once a phone connected, which read as a hung player.
    for (final phase in ['connected', 'confirm', 'authorized']) {
      await pumpNearby(tester, bleState(BleSetup(phase: phase, code: '0427')),
          animate: true);
      final mark = tester.widget<NearbyMark>(find.byType(NearbyMark));
      expect(mark.linked, isTrue, reason: phase);
      expect(mark.animate, isTrue, reason: phase);
    }
    await tester.pumpWidget(const SizedBox());
  });

  testWidgets('"Set up another way" opens the manual choices, and back returns',
      (tester) async {
    await pumpNearby(tester, bleState(const BleSetup(phase: 'advertising')));
    await tester.sendKeyEvent(LogicalKeyboardKey.enter);
    await tester.pumpAndSettle();
    expect(find.text('Set Up Your Nexiq Box'), findsOneWidget);
    await tester.sendKeyEvent(LogicalKeyboardKey.escape);
    await tester.pumpAndSettle();
    expect(find.text('Bring Your Phone Close'), findsOneWidget);
  });

  testWidgets('too many wrong codes are explained', (tester) async {
    await pumpNearby(tester, bleState(const BleSetup(phase: 'locked')));
    expect(find.text('Try Again in a Few Minutes'), findsOneWidget);
    expect(find.text('Set Up Another Way'), findsOneWidget);
  });
}
