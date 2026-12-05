import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nexiq_player/widgets/menu_board.dart';

void main() {
  testWidgets('a sold-out item stays on the board', (tester) async {
    await tester.pumpWidget(
      const MaterialApp(
        home: MenuBoard(
          menu: {
            'name': 'Lunch',
            'sections': [
              {
                'name': 'Mains',
                'items': [
                  {
                    'name': 'Burger',
                    'price_cents': 899,
                    'currency': 'GBP',
                    'sold_out': true,
                    'offer': {
                      'label': 'Lunch',
                      'kind': 'percent',
                      'amount': 10
                    },
                  },
                ],
              },
            ],
          },
        ),
      ),
    );
    expect(find.text('Burger'), findsOneWidget);
    expect(find.text('Sold out'), findsOneWidget);
    expect(find.text('Lunch'), findsWidgets);
    expect(find.text('£8.09'), findsOneWidget);
  });

  testWidgets('a board shape with gradient and shadow paints both',
      (tester) async {
    tester.view.physicalSize = const Size(1920, 1080);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.reset);
    await tester.pumpWidget(
      const MaterialApp(
        home: MenuBoard(
          menu: {
            'name': 'Paint',
            'style': {
              'preset': 'list',
              'elements': [
                {
                  'id': 's',
                  'kind': 'shape',
                  'x': 20,
                  'y': 20,
                  'w': 40,
                  'h': 40,
                  'shape': 'round',
                  'color': '#ff0000',
                  'fill_to': '#0000ff',
                  'fill_angle': 0,
                  'shadow': {'x': 4, 'y': 8, 'blur': 12, 'color': '#00000080'},
                },
              ],
            },
          },
        ),
      ),
    );
    expect(find.byType(MenuBoard), findsOneWidget);
    final boxes = tester.widgetList<DecoratedBox>(find.byType(DecoratedBox));
    expect(
      boxes.any((box) {
        final d = box.decoration;
        return d is BoxDecoration &&
            d.gradient is LinearGradient &&
            (d.boxShadow?.isNotEmpty ?? false);
      }),
      isTrue,
    );
  });
}
