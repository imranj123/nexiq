import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nexiq_player/widgets/tv_frame.dart';

// A Pi has no system fonts: text with no family draws nothing. Settings'
// buttons went blank when their label style replaced the app's (Inter)
// instead of adding to it.
void main() {
  testWidgets('choices keep the app font, focused or not', (tester) async {
    tester.view.physicalSize = const Size(1920, 1080);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.reset);
    await tester.pumpWidget(MaterialApp(
      theme: ThemeData(fontFamily: 'Inter'),
      home: TvStage(
        swapKey: 'settings',
        title: 'Settings',
        choices: [
          TvChoice(label: 'General', onActivate: () {}),
          TvChoice(label: 'Network', onActivate: () {}),
        ],
      ),
    ));
    await tester.pumpAndSettle();
    for (final label in ['General', 'Network']) {
      final rich = tester.widget<RichText>(find.descendant(
          of: find.text(label), matching: find.byType(RichText)));
      expect(rich.text.style?.fontFamily, 'Inter', reason: label);
    }
  });
}
