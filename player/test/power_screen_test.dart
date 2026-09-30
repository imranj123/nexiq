import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nexiq_player/screens/power_screen.dart';

// Shutting down showed still text, then the screen went dark: something
// moves while it works, and it says when it's safe to unplug.
void main() {
  Future<void> show(WidgetTester tester, String action) async {
    tester.view.physicalSize = const Size(1920, 1080);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.reset);
    await tester.pumpWidget(MaterialApp(home: PowerScreen(action: action)));
    await tester.pump(const Duration(seconds: 1));
  }

  testWidgets('shutting down moves, and says when to unplug', (tester) async {
    await show(tester, 'shutdown');
    expect(find.text('Shutting Down'), findsOneWidget);
    expect(find.byType(LinearProgressIndicator), findsOneWidget);
    expect(find.textContaining('Saving everything'), findsOneWidget);
    expect(find.text('Wait until the screen goes dark before unplugging.'),
        findsOneWidget);
  });

  testWidgets('restarting moves, and says it comes back', (tester) async {
    await show(tester, 'reboot');
    expect(find.text('Restarting'), findsOneWidget);
    expect(find.byType(LinearProgressIndicator), findsOneWidget);
    expect(find.textContaining('about a minute'), findsOneWidget);
    expect(find.text('Leave the power connected.'), findsOneWidget);
  });
}
