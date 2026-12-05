import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nexiq_player/widgets/menu_board.dart';

Map<String, dynamic> piece(
        String id, String kind, Map<String, dynamic> extra) =>
    {
      'id': id,
      'kind': kind,
      'x': 5,
      'y': 5,
      'w': 20,
      'h': 12,
      'text': '',
      'size': 28,
      'color': '',
      'enter': 'none',
      'delay': 0,
      'duration': 0,
      'ease': 'ease-out',
      'photo': '',
      'price': '',
      'name_style': '',
      'card': '',
      'product_id': '',
      'parts': <Map<String, dynamic>>[],
      'category': '',
      'page_size': 0,
      'page_every': 0,
      'page_enter': '',
      ...extra,
    };

Map<String, dynamic> part(String id, String kind, Map<String, dynamic> extra) =>
    {
      'id': id,
      'kind': kind,
      'x': 0,
      'y': 0,
      'w': 100,
      'h': 100,
      'shape': '',
      'field': '',
      'text': '',
      'size': 0,
      'color': '',
      'align': 'start',
      'fit': '',
      'source': '',
      'media_id': '',
      'points': <Map<String, dynamic>>[],
      'fade': '',
      'angle': 0,
      'end': '',
      ...extra,
    };

Map<String, dynamic> item(String id, String name, int cents) => {
      'id': id,
      'product_id': id,
      'name': name,
      'price_cents': cents,
      'currency': 'GBP'
    };

/// The sample board the admin designer's preview is checked against: one of
/// each layer, drawn at 1920×1080 the way a screen draws it.
final menu = <String, dynamic>{
  'name': 'Lunch',
  'sections': [
    {
      'name': 'Coffee',
      'items': [
        item('p1', 'Flat white', 420),
        item('p2', 'Latte', 450),
        item('p3', 'Mocha', 490)
      ],
    },
    {
      'name': 'Bakery',
      'items': [item('p4', 'Croissant', 310)],
    },
  ],
  'style': {
    'preset': 'list',
    'elements': [
      piece('t', 'text', {
        'x': 5,
        'y': 5,
        'w': 60,
        'h': 12,
        'text': "Today's specials",
        'size': 64
      }),
      piece('b', 'badge',
          {'x': 75, 'y': 6, 'w': 18, 'h': 9, 'text': 'NEW', 'size': 36}),
      piece('bar', 'bar',
          {'x': 0, 'y': 20, 'w': 100, 'h': 7, 'text': 'COFFEE', 'size': 32}),
      piece('list', 'products', {'x': 5, 'y': 30, 'w': 55, 'h': 64}),
      piece('card', 'product', {
        'x': 66,
        'y': 30,
        'w': 28,
        'h': 64,
        'product_id': 'p1',
        'parts': [
          part('bg', 'shape', {'shape': 'round', 'color': '#f5a623'}),
          part('name', 'text',
              {'field': 'name', 'x': 8, 'y': 60, 'w': 84, 'h': 14, 'size': 36}),
          part('price', 'text', {
            'field': 'price',
            'x': 8,
            'y': 76,
            'w': 50,
            'h': 12,
            'size': 30
          }),
        ],
      }),
    ],
  },
};

void main() {
  testWidgets('a designed board draws the way the designer previews it',
      (tester) async {
    tester.view.physicalSize = const Size(1920, 1080);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.reset);
    await tester.pumpWidget(MaterialApp(
        debugShowCheckedModeBanner: false, home: MenuBoard(menu: menu)));
    await tester.pump(const Duration(seconds: 2));
    expect(find.text("Today's specials"), findsOneWidget);
    expect(find.text('Croissant'), findsOneWidget);
    expect(find.text('Flat white'), findsWidgets);
    await expectLater(find.byType(MenuBoard),
        matchesGoldenFile('goldens/menu_board_design.png'));
  });

  testWidgets('a board with gradient and shadow matches the golden',
      (tester) async {
    tester.view.physicalSize = const Size(1920, 1080);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.reset);
    final painted = <String, dynamic>{
      ...menu,
      'style': {
        'preset': 'list',
        'elements': [
          piece('s', 'shape', {
            'x': 20,
            'y': 20,
            'w': 40,
            'h': 40,
            'shape': 'round',
            'color': '#f5a623',
            'fill_to': '#8b1e3f',
            'fill_angle': 90,
            'radius': 12,
            'stroke': '#ffffff',
            'stroke_width': 2,
            'shadow': {'x': 4, 'y': 8, 'blur': 16, 'color': '#00000080'},
          }),
        ],
      },
    };
    await tester.pumpWidget(MaterialApp(
        debugShowCheckedModeBanner: false, home: MenuBoard(menu: painted)));
    await tester.pump(const Duration(seconds: 2));
    await expectLater(find.byType(MenuBoard),
        matchesGoldenFile('goldens/menu_board_paint.png'));
  });
}
