import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nexiq_player/theme/tv.dart';
import 'package:nexiq_player/widgets/tv_frame.dart';

// Settings and the no-content page each paint their own background, and the
// leaving page is gone before the next one fades in. With nothing behind
// them, every page change flashed black on the TV.
void main() {
  testWidgets('the canvas stays behind the pages while they change',
      (tester) async {
    Widget at(String page) => MaterialApp(
          home: Scaffold(
            backgroundColor: Colors.black,
            body: TvPageSwitcher(
              child: SizedBox.expand(key: ValueKey(page), child: Text(page)),
            ),
          ),
        );
    await tester.pumpWidget(at('empty'));
    await tester.pumpWidget(at('settings'));
    // Halfway: the leaving page has faded out, the next one not yet in.
    await tester.pump(TvMotion.push ~/ 2);

    final canvas = find.byKey(const Key('tv-canvas'));
    expect(canvas, findsOneWidget);
    final faded = find.ancestor(of: canvas, matching: find.byType(Opacity));
    expect(faded, findsNothing, reason: 'the canvas never fades');
    expect(tester.getSize(canvas),
        tester.view.physicalSize / tester.view.devicePixelRatio);
    await tester.pumpAndSettle();
    expect(find.text('settings'), findsOneWidget);
    expect(find.text('empty'), findsNothing);
  });
}
