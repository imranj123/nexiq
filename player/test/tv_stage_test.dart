import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nexiq_player/widgets/tv_frame.dart';

void main() {
  testWidgets('arrow down moves focus and enter activates that row',
      (tester) async {
    var activated = '';
    await tester.pumpWidget(
      MaterialApp(
        home: TvStage(
          swapKey: 'language',
          title: 'Language',
          choices: [
            TvChoice(label: 'English', onActivate: () => activated = 'en'),
            TvChoice(label: 'Deutsch', onActivate: () => activated = 'de'),
          ],
        ),
      ),
    );
    await tester.pump();

    await tester.sendKeyEvent(LogicalKeyboardKey.enter);
    await tester.pump();
    expect(activated, 'en');

    activated = '';
    await tester.sendKeyEvent(LogicalKeyboardKey.arrowDown);
    await tester.pump();
    await tester.sendKeyEvent(LogicalKeyboardKey.enter);
    await tester.pump();
    expect(activated, 'de');
  });

  testWidgets('the title settles into the next step', (tester) async {
    await tester.pumpWidget(
      const MaterialApp(
        home: TvStage(swapKey: 'chooser', title: 'Set Up Your Nexiq Box'),
      ),
    );
    await tester.pumpWidget(
      const MaterialApp(
        home: TvStage(swapKey: 'pair', title: 'Pair Your Phone', forward: true),
      ),
    );
    expect(find.text('Pair Your Phone'), findsOneWidget);
    await tester.pump(const Duration(milliseconds: 160));
    expect(_opacityOf(tester, 'Set Up Your Nexiq Box'), 0);
    expect(_opacityOf(tester, 'Pair Your Phone'), 0);
    await tester.pump(const Duration(milliseconds: 240));
    expect(find.text('Set Up Your Nexiq Box'), findsNothing);
    expect(_opacityOf(tester, 'Pair Your Phone'), 1);
  });
}

double _opacityOf(WidgetTester tester, String text) {
  final opacity = tester.widget<Opacity>(
    find.ancestor(of: find.text(text), matching: find.byType(Opacity)).first,
  );
  return opacity.opacity;
}
