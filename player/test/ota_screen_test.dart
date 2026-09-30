import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nexiq_player/models/ota_state.dart';
import 'package:nexiq_player/screens/ota_screen.dart';

// On a Pi 3 the last step sat on "Confirming the update started correctly."
// with nothing moving, which read as a hung screen.
void main() {
  Future<void> show(WidgetTester tester, OtaStatus ota) async {
    tester.view.physicalSize = const Size(1920, 1080);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.reset);
    await tester.pumpWidget(MaterialApp(home: OtaScreen(ota: ota)));
    await tester
        .pump(const Duration(seconds: 1)); // it keeps moving: never settles
  }

  LinearProgressIndicator bar(WidgetTester tester) => tester
      .widget<LinearProgressIndicator>(find.byType(LinearProgressIndicator));

  testWidgets('every step shows something moving', (tester) async {
    for (final phase in [
      'verifying',
      'installing',
      'reboot_pending',
      'confirming'
    ]) {
      await show(tester, OtaStatus(phase: phase, version: '0.0.5'));
      expect(find.byType(LinearProgressIndicator), findsOneWidget,
          reason: phase);
      expect(bar(tester).value, isNull,
          reason: '$phase: no progress reported, so it runs on its own');
      expect(find.text('Leave the power connected.'), findsOneWidget,
          reason: phase);
    }
    await show(tester,
        const OtaStatus(phase: 'downloading', version: '0.0.5', progress: 0.4));
    expect(bar(tester).value, 0.4);
  });

  testWidgets('the last step says what it does, and how long', (tester) async {
    await show(tester, const OtaStatus(phase: 'confirming', version: '0.0.5'));
    expect(find.text('Finishing Update'), findsOneWidget);
    expect(find.textContaining('Confirming the update started correctly'),
        findsNothing);
    expect(find.textContaining('Version 0.0.5 is running'), findsOneWidget);
    expect(find.textContaining('about a minute'), findsOneWidget);
  });
}
