import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nexiq_player/models/player_state.dart';
import 'package:nexiq_player/screens/empty_content_screen.dart';
import 'package:nexiq_player/widgets/pairing_panel.dart';
import 'package:nexiq_player/widgets/qr_mark.dart';

final now = DateTime.utc(2026, 9, 26, 12);

PlayerState unclaimed({String rejected = ''}) => PlayerState(
      deviceId: 'k5xq2m7a4bz3cdefgh2j',
      name: 'Lobby',
      setupComplete: true,
      claimed: false,
      cloudOnline: true,
      region: 'GB',
      language: 'en_GB',
      networkSsid: 'Venue',
      claimRejected: rejected,
      pairing: Pairing(
        code: 'ABCD-EFGH',
        claimUrl:
            'https://app.nexiq.app/claim?c=fZdncReSbv2uVr5YXDlldulherZkkWfq6YGbyMdwMAk',
        expiresAt: now.add(const Duration(minutes: 14, seconds: 5)),
      ),
    );

Future<void> pump(WidgetTester tester, Widget child) async {
  tester.view.physicalSize = const Size(1920, 1080);
  tester.view.devicePixelRatio = 1;
  addTearDown(tester.view.reset);
  await tester
      .pumpWidget(MaterialApp(debugShowCheckedModeBanner: false, home: child));
  await tester.pump(const Duration(seconds: 1));
}

void main() {
  test('countdown reads m:ss', () {
    expect(countdown(const Duration(minutes: 14, seconds: 5)), '14:05');
    expect(countdown(const Duration(seconds: -3)), '0:00');
  });

  test('a rejected claim says why', () {
    expect(claimRejectedMessage('expired'), contains('expired'));
    expect(claimRejectedMessage('wrong_org'), contains('another organization'));
    expect(claimRejectedMessage('plan_limit'), contains('no room'));
    expect(claimRejectedMessage('whatever'), contains('could not add'));
  });

  testWidgets('an unclaimed screen shows its code, a countdown and a QR code',
      (tester) async {
    await pump(tester, EmptyContentScreen(state: unclaimed(), now: () => now));
    expect(find.text('Add This Display'), findsOneWidget);
    expect(find.text('ABCD-EFGH'), findsOneWidget);
    expect(find.text('Expires in 14:05'), findsOneWidget);
    expect(find.byType(QrMark), findsOneWidget);
    await expectLater(find.byType(EmptyContentScreen),
        matchesGoldenFile('goldens/pairing.png'));
  });

  testWidgets('an expired code waits for the next one', (tester) async {
    await pump(
        tester,
        EmptyContentScreen(
            state: unclaimed(), now: () => now.add(const Duration(hours: 1))));
    expect(find.text('Getting a new code…'), findsOneWidget);
    expect(find.text('ABCD-EFGH'), findsNothing);
  });

  testWidgets('a rejected claim is explained on the TV', (tester) async {
    await pump(tester,
        EmptyContentScreen(state: unclaimed(rejected: 'used'), now: () => now));
    expect(find.textContaining('already used'), findsOneWidget);
  });

  testWidgets('a claimed screen with nothing to play says so', (tester) async {
    const claimed = PlayerState(
      deviceId: 'dev',
      name: 'Lobby',
      setupComplete: true,
      claimed: true,
      org: 'Acme',
      cloudOnline: true,
      region: 'GB',
      language: 'en_GB',
    );
    await pump(tester, const EmptyContentScreen(state: claimed));
    expect(find.textContaining('No Content'), findsOneWidget);
    expect(find.textContaining('In Acme'), findsOneWidget);
    expect(find.byType(QrMark), findsNothing);
  });
}
