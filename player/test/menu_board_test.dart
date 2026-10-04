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
}
