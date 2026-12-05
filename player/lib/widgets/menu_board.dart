import 'dart:async';
import 'dart:math' as math;

import 'package:flutter/material.dart';

/// A published menu. The style says how each product is arranged: where the
/// photo sits, how the name and price are drawn, and the card around them.
/// Sold-out items stay visible.
class MenuBoard extends StatelessWidget {
  const MenuBoard({super.key, required this.menu});

  final Map<String, dynamic> menu;

  @override
  Widget build(BuildContext context) {
    final look = MenuLook.from(menu['style']);
    final elements = _boardElements(menu['style']);
    if (elements.isNotEmpty) {
      return _DesignBoard(menu: menu, look: look, elements: elements);
    }
    final name = '${menu['name'] ?? ''}';
    final sections = _sections(menu['sections']);
    return ColoredBox(
      color: look.background,
      child: LayoutBuilder(
        builder: (context, constraints) {
          final scale =
              (constraints.maxHeight / 900).clamp(0.55, 1.6) * look.density;
          return Padding(
            padding: EdgeInsets.all(look.pad * scale),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                if (name.isNotEmpty)
                  Padding(
                    padding: EdgeInsets.only(bottom: 16 * scale),
                    child: Text(
                      name,
                      textAlign:
                          look.centered ? TextAlign.center : TextAlign.start,
                      style: TextStyle(
                        color: look.ink,
                        fontSize: 36 * scale * (look.nameSize / 22),
                        fontWeight: FontWeight.w700,
                      ),
                    ),
                  ),
                Expanded(
                  child: sections.isEmpty
                      ? Center(
                          child: Text(
                            'Nothing on this menu yet',
                            style: TextStyle(color: look.muted, fontSize: 22),
                          ),
                        )
                      : ListView(
                          children: [
                            for (final section in sections)
                              _Section(
                                  section: section, look: look, scale: scale),
                          ],
                        ),
                ),
              ],
            ),
          );
        },
      ),
    );
  }
}

List<Map<String, dynamic>> _boardElements(dynamic style) {
  if (style is! Map) return const [];
  final raw = style['elements'];
  if (raw is! List || raw.isEmpty) return const [];
  return [
    for (final item in raw)
      if (item is Map) Map<String, dynamic>.from(item),
  ];
}

/// A free board: each piece is a percentage of the screen and plays an entrance.
class _DesignBoard extends StatelessWidget {
  const _DesignBoard(
      {required this.menu, required this.look, required this.elements});

  final Map<String, dynamic> menu;
  final MenuLook look;
  final List<Map<String, dynamic>> elements;

  @override
  Widget build(BuildContext context) {
    return ColoredBox(
      color: look.background,
      child: LayoutBuilder(
        builder: (context, constraints) {
          final w = constraints.maxWidth;
          final h = constraints.maxHeight;
          final scale = (h / 900).clamp(0.55, 1.6).toDouble();
          return Stack(
            fit: StackFit.expand,
            clipBehavior: Clip.none,
            children: [
              for (final el in elements)
                if (el['hidden'] != true)
                  Positioned(
                    left: _pct(el['x']) / 100 * w,
                    top: _pct(el['y']) / 100 * h,
                    width: _pct(el['w'], 20) / 100 * w,
                    height: _pct(el['h'], 12) / 100 * h,
                    child: _layerChrome(
                      el,
                      _Enter(
                        kind: '${el['enter'] ?? 'none'}',
                        delayMs: el['delay'] is num
                            ? (el['delay'] as num).round()
                            : 0,
                        durationMs:
                            el['duration'] is num && (el['duration'] as num) > 0
                                ? (el['duration'] as num).round()
                                : 700,
                        ease: '${el['ease'] ?? ''}',
                        child: _Piece(
                            element: el, menu: menu, look: look, scale: scale),
                      ),
                    ),
                  ),
            ],
          );
        },
      ),
    );
  }
}

class _Enter extends StatefulWidget {
  const _Enter(
      {required this.kind,
      required this.delayMs,
      required this.durationMs,
      required this.ease,
      required this.child});

  final String kind;
  final int delayMs;
  final int durationMs;
  final String ease;
  final Widget child;

  @override
  State<_Enter> createState() => _EnterState();
}

class _EnterState extends State<_Enter> with SingleTickerProviderStateMixin {
  late final AnimationController _play;

  @override
  void initState() {
    super.initState();
    final length = widget.durationMs.clamp(80, 4000).toInt();
    _play = AnimationController(
        vsync: this, duration: Duration(milliseconds: length));
    if (widget.kind == 'none' || widget.kind.isEmpty) {
      _play.value = 1;
      return;
    }
    final wait = widget.delayMs.clamp(0, 4000).toInt();
    Future<void>.delayed(Duration(milliseconds: wait), () {
      if (mounted) _play.forward();
    });
  }

  @override
  void dispose() {
    _play.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    if (widget.kind == 'none' || widget.kind.isEmpty) return widget.child;
    return AnimatedBuilder(
      animation: _play,
      builder: (context, child) {
        final curve = widget.ease == 'linear'
            ? Curves.linear
            : widget.ease == 'ease'
                ? Curves.easeInOut
                : Curves.easeOutCubic;
        final t = curve.transform(_play.value);
        final dy = widget.kind == 'rise' ? (1 - t) * 28 : 0.0;
        final scale = widget.kind == 'pop' ? 0.86 + 0.14 * t : 1.0;
        return Opacity(
          opacity: t,
          child: Transform.translate(
            offset: Offset(0, dy),
            child: Transform.scale(scale: scale, child: child),
          ),
        );
      },
      child: widget.child,
    );
  }
}

class _Piece extends StatelessWidget {
  const _Piece(
      {required this.element,
      required this.menu,
      required this.look,
      required this.scale});

  final Map<String, dynamic> element;
  final Map<String, dynamic> menu;
  final MenuLook look;
  final double scale;

  @override
  Widget build(BuildContext context) {
    final kind = '${element['kind']}';
    final text = '${element['text'] ?? ''}';
    final size = (element['size'] is num && (element['size'] as num) > 0
            ? (element['size'] as num).toDouble()
            : 28) *
        scale;
    final color = _hex(element['color'],
        kind == 'bar' || kind == 'badge' ? look.accent : look.ink);
    switch (kind) {
      case 'products':
        final parts = element['parts'];
        return DecoratedBox(
          decoration: _paintBox(element, Colors.transparent, 0, scale),
          child: _PagedProducts(
            menu: menu,
            look: look,
            scale: scale,
            color: color,
            size: size,
            photo: '${element['photo'] ?? ''}',
            parts: parts is List ? parts : const [],
            category: '${element['category'] ?? ''}',
            pageSize: _num(element['page_size'], 0).round(),
            pageEvery: _num(element['page_every'], 0).round(),
            pageEnter: '${element['page_enter'] ?? ''}',
          ),
        );
      case 'product':
        final item = _findItem(menu, '${element['product_id'] ?? ''}');
        if (item == null) {
          return Align(
              alignment: Alignment.centerLeft,
              child: Text('Product',
                  style: TextStyle(color: color, fontSize: size * 0.5)));
        }
        final parts = element['parts'];
        final card = parts is List && parts.isNotEmpty
            ? _CardComponent(parts: parts, item: item, look: look, scale: scale)
            : _Product(
                item: item, look: _withCard(look, element), scale: scale);
        return DecoratedBox(
            decoration: _paintBox(element, Colors.transparent, 0, scale),
            child: card);
      case 'badge':
        return Align(
          alignment: Alignment.centerLeft,
          child: DecoratedBox(
            decoration: _paintBox(element, color, 999, scale),
            child: Padding(
              padding: EdgeInsets.symmetric(
                  horizontal: 18 * scale, vertical: 8 * scale),
              child: Text(text.isEmpty ? 'Offer' : text,
                  style: TextStyle(
                      color: _onAccent(color),
                      fontSize: size * 0.7,
                      fontWeight: FontWeight.w800)),
            ),
          ),
        );
      case 'bar':
        return DecoratedBox(
          decoration: _paintBox(element, color, 0, scale),
          child: Align(
            alignment: Alignment.centerLeft,
            child: Padding(
              padding: EdgeInsets.symmetric(horizontal: 16 * scale),
              child: Text(text,
                  style: TextStyle(
                      color: _onAccent(color),
                      fontSize: size * 0.55,
                      fontWeight: _weight(element['weight'], FontWeight.w800),
                      letterSpacing: 1.2)),
            ),
          ),
        );
      case 'shape':
      case 'image':
      case 'line':
        return _BoardArt(element: element, look: look, scale: scale);
      default:
        return DecoratedBox(
          decoration: _paintBox(element, Colors.transparent, 0, scale),
          child: FittedBox(
            fit: BoxFit.scaleDown,
            alignment: '${element['align']}' == 'center'
                ? Alignment.center
                : Alignment.centerLeft,
            child: Text(text,
                style: TextStyle(
                    color: color,
                    fontSize: size,
                    fontWeight: _weight(element['weight'], FontWeight.w800),
                    height: 1.05)),
          ),
        );
    }
  }
}

class _PagedProducts extends StatefulWidget {
  const _PagedProducts({
    required this.menu,
    required this.look,
    required this.scale,
    required this.color,
    required this.size,
    required this.photo,
    required this.parts,
    required this.category,
    required this.pageSize,
    required this.pageEvery,
    required this.pageEnter,
  });

  final Map<String, dynamic> menu;
  final MenuLook look;
  final double scale;
  final Color color;
  final double size;
  final String photo;
  final List<dynamic> parts;
  final String category;
  final int pageSize;
  final int pageEvery;
  final String pageEnter;

  @override
  State<_PagedProducts> createState() => _PagedProductsState();
}

class _PagedProductsState extends State<_PagedProducts> {
  Timer? _timer;
  int _page = 0;

  @override
  void initState() {
    super.initState();
    _arm();
  }

  @override
  void didUpdateWidget(covariant _PagedProducts old) {
    super.didUpdateWidget(old);
    if (old.category != widget.category ||
        old.pageSize != widget.pageSize ||
        old.pageEvery != widget.pageEvery) {
      _page = 0;
      _arm();
    }
  }

  @override
  void dispose() {
    _timer?.cancel();
    super.dispose();
  }

  void _arm() {
    _timer?.cancel();
    if (widget.pageEvery <= 0 || _pageCount() < 2) return;
    _timer = Timer.periodic(Duration(seconds: widget.pageEvery), (_) {
      if (!mounted) return;
      setState(() => _page = (_page + 1) % _pageCount());
    });
  }

  List<Map<String, dynamic>> _matched() {
    final want = widget.category.trim().toLowerCase();
    final items = <Map<String, dynamic>>[];
    for (final section in _sections(widget.menu['sections'])) {
      for (final item in _items(section['items'])) {
        final got = '${item['category'] ?? ''}'.trim().toLowerCase();
        if (want.isEmpty || got == want) items.add(item);
      }
    }
    return items;
  }

  int _pageCount() {
    final count = _matched().length;
    if (widget.pageSize <= 0 || count == 0) return 1;
    return (count / widget.pageSize).ceil();
  }

  List<Map<String, dynamic>> _visible() {
    final all = _matched();
    if (widget.pageSize <= 0 || all.length <= widget.pageSize) return all;
    final start = _page * widget.pageSize;
    if (start >= all.length) return all.take(widget.pageSize).toList();
    return all.skip(start).take(widget.pageSize).toList();
  }

  Map<String, dynamic> _menuForPage() {
    if (widget.category.trim().isEmpty && widget.pageSize <= 0) {
      return widget.menu;
    }
    return {
      ...widget.menu,
      'sections': [
        {'name': widget.category.trim(), 'items': _visible()},
      ],
    };
  }

  @override
  Widget build(BuildContext context) {
    final block = _ProductBlock(
      key: ValueKey(_page),
      menu: _menuForPage(),
      look: widget.look,
      scale: widget.scale,
      color: widget.color,
      size: widget.size,
      photo: widget.photo,
      parts: widget.parts,
    );
    if (widget.pageEnter == 'none' || widget.pageEvery <= 0) return block;
    return AnimatedSwitcher(
      duration: const Duration(milliseconds: 450),
      switchInCurve: Curves.easeOutCubic,
      transitionBuilder: (child, animation) {
        if (widget.pageEnter == 'slide') {
          final offset =
              Tween<Offset>(begin: const Offset(0.12, 0), end: Offset.zero)
                  .animate(animation);
          return SlideTransition(
              position: offset,
              child: FadeTransition(opacity: animation, child: child));
        }
        return FadeTransition(opacity: animation, child: child);
      },
      child: block,
    );
  }
}

class _ProductBlock extends StatelessWidget {
  const _ProductBlock(
      {super.key,
      required this.menu,
      required this.look,
      required this.scale,
      required this.color,
      required this.size,
      this.photo = '',
      this.parts = const []});

  final Map<String, dynamic> menu;
  final MenuLook look;
  final double scale;
  final Color color;
  final double size;
  final String photo;
  final List<dynamic> parts;

  @override
  Widget build(BuildContext context) {
    if (parts.isNotEmpty) {
      final sections = _sections(menu['sections']);
      final heading =
          sections.length == 1 ? '${sections.first['name'] ?? ''}' : '';
      final items = [
        for (final section in sections) ..._items(section['items'])
      ];
      return LayoutBuilder(
        builder: (context, box) {
          final gap = 12.0 * scale;
          final count = items.isEmpty ? 1 : items.length;
          final head = heading.isEmpty ? 0.0 : size * 0.7;
          final availH = math.max(1.0, box.maxHeight - head);
          final availW = math.max(1.0, box.maxWidth - gap * (count - 1));
          var cardW = availH * 0.75;
          if (cardW * count > availW) cardW = availW / count;
          final cardH = math.min(availH, cardW / 0.75);
          final row = Row(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              for (var i = 0; i < items.length; i++)
                Padding(
                  padding:
                      EdgeInsets.only(right: i == items.length - 1 ? 0 : gap),
                  child: SizedBox(
                    width: cardW,
                    height: cardH,
                    child: _CardComponent(
                        parts: parts,
                        item: items[i],
                        look: this.look,
                        scale: scale),
                  ),
                ),
            ],
          );
          if (heading.isEmpty) return row;
          return Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(heading,
                  style: TextStyle(
                      color: this.look.accent,
                      fontSize: size * 0.45,
                      fontWeight: FontWeight.w800)),
              row,
            ],
          );
        },
      );
    }
    final look = _withPhoto(this.look, photo);
    final rows = <Widget>[];
    for (final section in _sections(menu['sections'])) {
      final heading = '${section['name'] ?? ''}';
      if (heading.isNotEmpty) {
        rows.add(Padding(
          padding: EdgeInsets.only(top: 8 * scale, bottom: 4 * scale),
          child: Text(heading,
              style: TextStyle(
                  color: look.accent,
                  fontSize: size * 0.45,
                  fontWeight: FontWeight.w800)),
        ));
      }
      for (final item in _items(section['items'])) {
        if (look.photo == 'cutout') {
          rows.add(_Product(item: item, look: look, scale: scale));
          continue;
        }
        final sold = item['sold_out'] == true;
        final price = _cents(item['price_cents']);
        final sale = _priced(item);
        final image = '${item['image_url'] ?? ''}';
        rows.add(Padding(
          padding: EdgeInsets.symmetric(vertical: 3 * scale),
          child: Row(
            children: [
              if (look.photos && look.photo != 'none' && image.isNotEmpty) ...[
                _Photo(
                  url: image,
                  height: look.photo == 'cutout' ? size * 0.9 : size * 0.7,
                  width: look.photo == 'cutout' ? size * 0.9 : size * 0.7,
                  radius: look.photo == 'cutout' ? 0 : 1000,
                  circle: look.photo != 'cutout',
                  fit: look.photo == 'cutout' ? BoxFit.contain : BoxFit.cover,
                ),
                SizedBox(width: 8 * scale),
              ],
              Expanded(
                child: Text(
                  '${item['name'] ?? ''}',
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: TextStyle(
                    color: color,
                    fontSize: size * 0.42,
                    decoration: sold ? TextDecoration.lineThrough : null,
                  ),
                ),
              ),
              Text(
                sold
                    ? 'Sold out'
                    : _money(sale ?? price, '${item['currency'] ?? 'GBP'}'),
                style: TextStyle(
                    color: look.accent,
                    fontSize: size * 0.42,
                    fontWeight: FontWeight.w700),
              ),
            ],
          ),
        ));
      }
    }
    return ListView(padding: EdgeInsets.zero, children: rows);
  }
}

double _pct(dynamic value, [double fallback = 0]) {
  if (value is num) return value.toDouble();
  return fallback;
}

List<Map<String, dynamic>> _sections(dynamic raw) {
  if (raw is! List) return const [];
  return [
    for (final item in raw)
      if (item is Map) Map<String, dynamic>.from(item),
  ];
}

List<Map<String, dynamic>> _items(dynamic raw) {
  if (raw is! List) return const [];
  return [
    for (final item in raw)
      if (item is Map) Map<String, dynamic>.from(item),
  ];
}

/// How one board draws its products. A missing field uses the preset.
class MenuLook {
  const MenuLook({
    required this.background,
    required this.accent,
    required this.ink,
    required this.muted,
    required this.cardColor,
    required this.columns,
    required this.photo,
    required this.price,
    required this.nameStyle,
    required this.card,
    required this.radius,
    required this.density,
    required this.section,
    required this.centered,
    required this.photos,
    required this.description,
    required this.nutrition,
    required this.pad,
    required this.gap,
    required this.nameSize,
    required this.priceSize,
    required this.bodySize,
    required this.weight,
    required this.tracking,
  });

  final Color background;
  final Color accent;
  final Color ink;
  final Color muted;
  final Color cardColor;
  final int columns;
  final String photo;
  final String price;
  final String nameStyle;
  final String card;
  final double radius;
  final double density;
  final String section;
  final bool centered;
  final bool photos;
  final bool description;
  final bool nutrition;
  final double pad;
  final double gap;
  final double nameSize;
  final double priceSize;
  final double bodySize;
  final FontWeight weight;
  final double tracking;

  factory MenuLook.from(dynamic raw) {
    final style =
        raw is Map ? Map<String, dynamic>.from(raw) : const <String, dynamic>{};
    final preset = switch ('${style['preset'] ?? 'list'}') {
      'deals' || 'columns' || 'cards' => '${style['preset']}',
      _ => 'list',
    };
    final base = switch (preset) {
      'deals' => _preset(
          bg: 0xFF141414,
          accent: 0xFFF5C518,
          ink: 0xFFFFFFFF,
          muted: 0xFFC8C8C8,
          columns: 3,
          photo: 'top',
          price: 'chip',
          section: 'none',
        ),
      'columns' => _preset(
          bg: 0xFFF4F7F5,
          accent: 0xFF1B8F3A,
          ink: 0xFF142016,
          muted: 0xFF3D4A40,
          columns: 2,
          photo: 'left',
          price: 'trailing',
          section: 'bar',
          radius: 0,
          density: 0.9,
        ),
      'cards' => _preset(
          bg: 0xFFF6F1E7,
          accent: 0xFFF5C518,
          ink: 0xFF1A1A1A,
          muted: 0xFF5C5346,
          columns: 3,
          photo: 'top',
          price: 'below',
          name: 'banner',
          section: 'none',
          centered: true,
        ),
      _ => _preset(
          bg: 0xFF121214,
          accent: 0xFFFFB020,
          ink: 0xFFFFFFFF,
          muted: 0xB3FFFFFF,
          columns: 1,
          photo: 'left',
          price: 'trailing',
          section: 'text',
        ),
    };
    final columns = style['columns'];
    final count =
        columns is num && columns > 0 ? columns.round() : base.columns;
    final background = _hex(style['background'], base.background);
    return MenuLook(
      background: background,
      accent: _hex(style['accent'], base.accent),
      ink: _hex(style['ink'], base.ink),
      muted: _hex(style['muted'], base.muted),
      cardColor: _hex(style['card_color'], base.cardColor),
      columns: count < 1 ? 1 : (count > 3 ? 3 : count),
      photo: _choice(
          style['photo'],
          const {'left', 'top', 'circle', 'wide', 'none', 'cutout'},
          base.photo),
      price: _choice(style['price'],
          const {'trailing', 'chip', 'banner', 'below'}, base.price),
      nameStyle: _choice(style['name_style'],
          const {'plain', 'banner', 'upper'}, base.nameStyle),
      card: _choice(
          style['card'], const {'plain', 'filled', 'outline'}, base.card),
      radius: switch ('${style['radius'] ?? ''}') {
        'sharp' => 0.0,
        'round' => 28.0,
        'soft' => 12.0,
        _ => base.radius,
      },
      density: switch ('${style['density'] ?? ''}') {
        'compact' => 0.85,
        'roomy' => 1.2,
        'regular' => 1.0,
        _ => base.density,
      },
      section: _choice(style['section'], const {'text', 'bar', 'pill', 'none'},
          base.section),
      centered: style['align'] == 'center' ||
          (style['align'] == null && base.centered),
      photos:
          style['show_photos'] is bool ? style['show_photos'] as bool : true,
      description: style['show_description'] is bool
          ? style['show_description'] as bool
          : true,
      nutrition: style['show_nutrition'] is bool
          ? style['show_nutrition'] as bool
          : base.nutrition,
      pad: _px(style['pad'], 28),
      gap: _px(style['gap'], 16),
      nameSize: _px(style['name_size'], 22),
      priceSize: _px(style['price_size'], 0),
      bodySize: _px(style['body_size'], 15),
      weight: _weight(style['weight']),
      tracking: _num(style['tracking'], 0),
    );
  }
}

class _Preset {
  const _Preset({
    required this.background,
    required this.accent,
    required this.ink,
    required this.muted,
    required this.cardColor,
    required this.columns,
    required this.photo,
    required this.price,
    required this.nameStyle,
    required this.card,
    required this.radius,
    required this.density,
    required this.section,
    required this.centered,
    required this.nutrition,
  });

  final Color background;
  final Color accent;
  final Color ink;
  final Color muted;
  final Color cardColor;
  final int columns;
  final String photo;
  final String price;
  final String nameStyle;
  final String card;
  final double radius;
  final double density;
  final String section;
  final bool centered;
  final bool nutrition;
}

_Preset _preset({
  required int bg,
  required int accent,
  required int ink,
  required int muted,
  required int columns,
  required String photo,
  required String price,
  required String section,
  String name = 'plain',
  String card = 'plain',
  double radius = 12,
  double density = 1,
  bool centered = false,
  bool nutrition = false,
}) {
  return _Preset(
    background: Color(bg),
    accent: Color(accent),
    ink: Color(ink),
    muted: Color(muted),
    cardColor: Color(bg),
    columns: columns,
    photo: photo,
    price: price,
    nameStyle: name,
    card: card,
    radius: radius,
    density: density,
    section: section,
    centered: centered,
    nutrition: nutrition || section == 'text' || section == 'bar',
  );
}

class _Section extends StatelessWidget {
  const _Section(
      {required this.section, required this.look, required this.scale});

  final Map<String, dynamic> section;
  final MenuLook look;
  final double scale;

  @override
  Widget build(BuildContext context) {
    final items = _items(section['items']);
    final heading = '${section['name'] ?? ''}';
    return Padding(
      padding: EdgeInsets.only(bottom: 22 * scale),
      child: Column(
        crossAxisAlignment: look.centered
            ? CrossAxisAlignment.center
            : CrossAxisAlignment.stretch,
        children: [
          if (look.section != 'none' && heading.isNotEmpty)
            _Heading(text: heading, look: look, scale: scale),
          if (look.columns <= 1)
            for (final item in items)
              _Product(item: item, look: look, scale: scale)
          else
            LayoutBuilder(
              builder: (context, constraints) {
                final gap = look.gap * scale;
                final width =
                    (constraints.maxWidth - gap * (look.columns - 1)) /
                        look.columns;
                return Wrap(
                  spacing: gap,
                  runSpacing: gap,
                  alignment: look.centered
                      ? WrapAlignment.center
                      : WrapAlignment.start,
                  children: [
                    for (final item in items)
                      SizedBox(
                          width: width,
                          child:
                              _Product(item: item, look: look, scale: scale)),
                  ],
                );
              },
            ),
        ],
      ),
    );
  }
}

class _Heading extends StatelessWidget {
  const _Heading({required this.text, required this.look, required this.scale});

  final String text;
  final MenuLook look;
  final double scale;

  @override
  Widget build(BuildContext context) {
    final label = Text(
      look.section == 'bar' ? text.toUpperCase() : text,
      textAlign: look.centered ? TextAlign.center : TextAlign.start,
      style: TextStyle(
        color: look.section == 'bar' ? Colors.white : look.muted,
        fontSize: 18 * scale,
        fontWeight: FontWeight.w700,
        letterSpacing: 0.6,
      ),
    );
    final pad = EdgeInsets.only(bottom: 10 * scale);
    if (look.section == 'bar') {
      return Padding(
        padding: pad,
        child: Container(
          color: look.accent,
          padding:
              EdgeInsets.symmetric(horizontal: 12 * scale, vertical: 8 * scale),
          child: label,
        ),
      );
    }
    if (look.section == 'pill') {
      return Padding(
        padding: pad,
        child: Align(
          alignment: look.centered ? Alignment.center : Alignment.centerLeft,
          child: Container(
            padding: EdgeInsets.symmetric(
                horizontal: 14 * scale, vertical: 6 * scale),
            decoration: BoxDecoration(
              color: look.accent,
              borderRadius: BorderRadius.circular(100),
            ),
            child: Text(
              text,
              style: TextStyle(
                  color: _onAccent(look.accent),
                  fontSize: 16 * scale,
                  fontWeight: FontWeight.w700),
            ),
          ),
        ),
      );
    }
    return Padding(padding: pad, child: label);
  }
}

class _CardComponent extends StatelessWidget {
  const _CardComponent(
      {required this.parts,
      required this.item,
      required this.look,
      required this.scale});

  final List<dynamic> parts;
  final Map<String, dynamic> item;
  final MenuLook look;
  final double scale;

  @override
  Widget build(BuildContext context) {
    return LayoutBuilder(
      builder: (context, box) {
        final width = box.maxWidth;
        final height = box.maxHeight;
        return Stack(
          clipBehavior: Clip.hardEdge,
          children: [
            for (final raw in parts)
              if (raw is Map && raw['hidden'] != true)
                Positioned(
                  left: width * _num(raw['x'], 0) / 100,
                  top: height * _num(raw['y'], 0) / 100,
                  width: width * _num(raw['w'], 4) / 100,
                  height: height * _num(raw['h'], 4) / 100,
                  child: _layerChrome(
                    raw,
                    _CardLayer(
                        part: Map<String, dynamic>.from(raw),
                        item: item,
                        look: look,
                        scale: scale),
                  ),
                ),
          ],
        );
      },
    );
  }
}

class _CardLayer extends StatelessWidget {
  const _CardLayer(
      {required this.part,
      required this.item,
      required this.look,
      required this.scale});

  final Map<String, dynamic> part;
  final Map<String, dynamic> item;
  final MenuLook look;
  final double scale;

  @override
  Widget build(BuildContext context) {
    if ('${part['kind']}' == 'text') return _words();
    return _picture();
  }

  Widget _picture() {
    final shape = '${part['shape'] ?? ''}';
    final fit = '${part['fit']}' == 'contain' ? BoxFit.contain : BoxFit.cover;
    final url = '${part['source']}' == 'product'
        ? '${item['image_url'] ?? ''}'
        : '${part['image_url'] ?? ''}';
    final painted = '${part['color'] ?? ''}';
    final fill =
        painted.isEmpty ? Colors.transparent : _hex(part['color'], look.accent);
    final body = Stack(
      fit: StackFit.expand,
      children: [
        DecoratedBox(decoration: _fillDecoration(fill)),
        if (url.isNotEmpty)
          Image.network(url,
              fit: fit, errorBuilder: (_, __, ___) => const SizedBox.shrink()),
      ],
    );
    final points = part['points'];
    Widget clipped;
    if (points is List && points.length >= 3) {
      clipped = ClipPath(clipper: _OutlineClip(points), child: body);
    } else if (shape == 'circle') {
      clipped = ClipOval(child: body);
    } else {
      final radius = _num(part['radius'], 0) > 0
          ? _num(part['radius'], 0) * scale
          : 18 * scale;
      clipped = shape == 'round' || _num(part['radius'], 0) > 0
          ? ClipRRect(borderRadius: BorderRadius.circular(radius), child: body)
          : ClipRect(child: body);
    }
    return _shadowBox(part, scale, clipped);
  }

  BoxDecoration _fillDecoration(Color fill) {
    final to = '${part['fill_to'] ?? ''}';
    if (to.isNotEmpty) return _paintBox(part, fill, 0, scale, shadow: false);
    final fade = '${part['fade'] ?? ''}';
    final endRaw = '${part['end'] ?? ''}';
    final angle =
        part['angle'] is num ? (part['angle'] as num).toDouble() : 0.0;
    if (fade.isEmpty && endRaw.isEmpty && angle == 0) {
      return BoxDecoration(color: fill);
    }
    final end = endRaw.isEmpty
        ? Colors.transparent
        : _hex(part['end'], Colors.transparent);
    final line = _fadeLine(fade, angle);
    return BoxDecoration(
      gradient:
          LinearGradient(begin: line.$1, end: line.$2, colors: [fill, end]),
    );
  }

  (Alignment, Alignment) _fadeLine(String fade, double angle) {
    switch (fade) {
      case 'top':
        return (Alignment.bottomCenter, Alignment.topCenter);
      case 'right':
        return (Alignment.centerLeft, Alignment.centerRight);
      case 'bottom':
        return (Alignment.topCenter, Alignment.bottomCenter);
      case 'left':
        return (Alignment.centerRight, Alignment.centerLeft);
    }
    final rad = angle * math.pi / 180;
    return (
      Alignment(-math.sin(rad), math.cos(rad)),
      Alignment(math.sin(rad), -math.cos(rad))
    );
  }

  Widget _words() {
    final field = '${part['field'] ?? 'text'}';
    final line = switch (field) {
      'name' => '${item['name'] ?? ''}',
      'price' => _money(_priced(item) ?? _cents(item['price_cents']),
          '${item['currency'] ?? 'GBP'}'),
      'description' => '${item['description'] ?? ''}',
      _ => '${part['text'] ?? ''}',
    };
    final designed = (part['size'] is num && (part['size'] as num) > 0
            ? (part['size'] as num).toDouble()
            : 22) *
        scale;
    final centered = '${part['align']}' == 'center';
    final words = LayoutBuilder(
      builder: (context, box) {
        final width = box.maxWidth <= 0 ? 1.0 : box.maxWidth;
        final height = box.maxHeight <= 0 ? 1.0 : box.maxHeight;
        final padX = width * 0.1;
        final padY = height * 0.16;
        final innerW = math.max(1.0, width - padX * 2);
        final innerH = math.max(1.0, height - padY * 2);
        final fromLine = innerW / math.max(line.length, 1) * 1.5;
        final font = math
            .min(designed, math.min(fromLine, innerH * 0.7))
            .clamp(8.0, 32.0);
        return Padding(
          padding: EdgeInsets.fromLTRB(padX, padY, padX, padY),
          child: Align(
            alignment: centered ? Alignment.center : Alignment.centerLeft,
            child: Text(
              line,
              maxLines: 2,
              overflow: TextOverflow.ellipsis,
              textAlign: centered ? TextAlign.center : TextAlign.start,
              style: TextStyle(
                  color: _hex(part['color'], look.ink),
                  fontSize: font,
                  fontWeight: _weight(part['weight'], FontWeight.w700),
                  height: 1.05),
            ),
          ),
        );
      },
    );
    return _shadowBox(part, scale, words);
  }
}

class _OutlineClip extends CustomClipper<Path> {
  _OutlineClip(this.points);

  final List<dynamic> points;

  @override
  Path getClip(Size size) {
    final path = Path();
    for (var i = 0; i < points.length; i++) {
      final point = points[i];
      if (point is! Map) continue;
      final x = size.width * _num(point['x'], 0) / 100;
      final y = size.height * _num(point['y'], 0) / 100;
      if (i == 0) {
        path.moveTo(x, y);
      } else {
        path.lineTo(x, y);
      }
    }
    path.close();
    return path;
  }

  @override
  bool shouldReclip(covariant _OutlineClip old) => old.points != points;
}

class _Product extends StatelessWidget {
  const _Product({required this.item, required this.look, required this.scale});

  final Map<String, dynamic> item;
  final MenuLook look;
  final double scale;

  @override
  Widget build(BuildContext context) {
    final sold = item['sold_out'] == true;
    final image = '${item['image_url'] ?? item['motion_url'] ?? ''}';
    if (look.photo == 'cutout') {
      return _Cutout(
          item: item, look: look, scale: scale, sold: sold, image: image);
    }
    final showPhoto = look.photos && look.photo != 'none' && image.isNotEmpty;
    final photo = showPhoto
        ? _Photo(
            url: image,
            height: (look.photo == 'wide'
                    ? 120
                    : look.photo == 'left'
                        ? 84
                        : 150) *
                scale,
            width: look.photo == 'left' || look.photo == 'circle'
                ? 84 * scale
                : double.infinity,
            radius: look.photo == 'circle' ? 1000 : look.radius,
            circle: look.photo == 'circle',
          )
        : null;
    final copy = _Copy(item: item, look: look, scale: scale, sold: sold);
    final price = _PriceMark(item: item, look: look, scale: scale, sold: sold);
    final cross =
        look.centered ? CrossAxisAlignment.center : CrossAxisAlignment.start;

    Widget body;
    if (look.photo == 'left' && photo != null) {
      body = Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          photo,
          SizedBox(width: look.gap * scale),
          Expanded(
            child: Column(
              crossAxisAlignment: cross,
              children: [
                if (look.price == 'chip' || look.price == 'banner') price,
                if (look.price == 'chip' || look.price == 'banner')
                  SizedBox(height: 6 * scale),
                copy,
                if (look.price == 'below') ...[
                  SizedBox(height: 6 * scale),
                  price
                ],
              ],
            ),
          ),
          if (look.price == 'trailing') price,
        ],
      );
    } else if (look.price == 'trailing' &&
        look.photo != 'top' &&
        look.photo != 'wide') {
      body = Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Expanded(child: copy),
          price,
        ],
      );
    } else {
      body = Column(
        crossAxisAlignment: cross,
        children: [
          if (photo != null && look.photo != 'left') photo,
          if (photo != null) SizedBox(height: 8 * scale),
          if (look.price == 'chip' || look.price == 'banner') price,
          if (look.price == 'chip' || look.price == 'banner')
            SizedBox(height: 6 * scale),
          if (look.price == 'trailing')
            Row(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Expanded(child: copy),
                price,
              ],
            )
          else
            copy,
          if (look.price == 'below') ...[SizedBox(height: 6 * scale), price],
        ],
      );
    }

    return Opacity(
      opacity: sold ? 0.55 : 1,
      child: Padding(
        padding: EdgeInsets.symmetric(vertical: look.gap * 0.5 * scale),
        child: _Frame(look: look, scale: scale, child: body),
      ),
    );
  }
}

/// The picture hangs out of the top of the card. The card is the name and price.
class _Cutout extends StatelessWidget {
  const _Cutout(
      {required this.item,
      required this.look,
      required this.scale,
      required this.sold,
      required this.image});

  final Map<String, dynamic> item;
  final MenuLook look;
  final double scale;
  final bool sold;
  final String image;

  @override
  Widget build(BuildContext context) {
    final show = look.photos && image.isNotEmpty;
    final plate = Column(
      mainAxisSize: MainAxisSize.min,
      children: [
        _Copy(item: item, look: look, scale: scale, sold: sold),
        SizedBox(height: 6 * scale),
        _PriceMark(item: item, look: look, scale: scale, sold: sold),
      ],
    );
    return Opacity(
      opacity: sold ? 0.55 : 1,
      child: Padding(
        padding: EdgeInsets.only(top: show ? 48 * scale : 0),
        child: Stack(
          clipBehavior: Clip.none,
          alignment: Alignment.topCenter,
          children: [
            Container(
              width: double.infinity,
              padding: EdgeInsets.fromLTRB(
                  12 * scale, (show ? 56 : 12) * scale, 12 * scale, 12 * scale),
              decoration: BoxDecoration(
                color: look.card == 'outline' ? null : look.cardColor,
                borderRadius: BorderRadius.circular(look.radius),
                border: look.card == 'outline'
                    ? Border.all(color: look.accent, width: 2)
                    : null,
              ),
              child: plate,
            ),
            if (show)
              Positioned(
                top: -40 * scale,
                child: _Photo(
                  url: image,
                  height: 96 * scale,
                  width: 96 * scale,
                  radius: 0,
                  circle: false,
                  fit: BoxFit.contain,
                ),
              ),
          ],
        ),
      ),
    );
  }
}

MenuLook _withPhoto(MenuLook look, String photo) {
  switch (photo) {
    case 'none':
      return _copyLook(look, photo: 'none', photos: false);
    case 'inside':
      return _copyLook(look, photo: 'top');
    case 'left':
    case 'top':
    case 'circle':
    case 'wide':
      return _copyLook(look, photo: photo, photos: true);
    case 'cutout':
      return _copyLook(look, photo: 'cutout', photos: true);
    default:
      return look;
  }
}

MenuLook _withCard(MenuLook look, Map<String, dynamic> element) {
  final next = _withPhoto(look, '${element['photo'] ?? ''}');
  final price = '${element['price'] ?? ''}';
  final name = '${element['name_style'] ?? ''}';
  final card = '${element['card'] ?? ''}';
  if (price.isEmpty && name.isEmpty && card.isEmpty) return next;
  return _copyLook(
    next,
    price: price.isEmpty ? null : price,
    nameStyle: name.isEmpty ? null : name,
    card: card.isEmpty ? null : card,
  );
}

MenuLook _copyLook(MenuLook look,
    {String? photo,
    bool? photos,
    String? price,
    String? nameStyle,
    String? card}) {
  return MenuLook(
    background: look.background,
    accent: look.accent,
    ink: look.ink,
    muted: look.muted,
    cardColor: look.cardColor,
    columns: look.columns,
    photo: photo ?? look.photo,
    price: price ?? look.price,
    nameStyle: nameStyle ?? look.nameStyle,
    card: card ?? look.card,
    radius: look.radius,
    density: look.density,
    section: look.section,
    centered: look.centered,
    photos: photos ?? look.photos,
    description: look.description,
    nutrition: look.nutrition,
    pad: look.pad,
    gap: look.gap,
    nameSize: look.nameSize,
    priceSize: look.priceSize,
    bodySize: look.bodySize,
    weight: look.weight,
    tracking: look.tracking,
  );
}

Map<String, dynamic>? _findItem(Map<String, dynamic> menu, String id) {
  if (id.isEmpty) return null;
  for (final section in _sections(menu['sections'])) {
    for (final item in _items(section['items'])) {
      if ('${item['product_id'] ?? item['id'] ?? ''}' == id) return item;
    }
  }
  return null;
}

class _Frame extends StatelessWidget {
  const _Frame({required this.look, required this.scale, required this.child});

  final MenuLook look;
  final double scale;
  final Widget child;

  @override
  Widget build(BuildContext context) {
    if (look.card == 'plain') return child;
    return Container(
      padding: EdgeInsets.all(12 * scale),
      decoration: BoxDecoration(
        color: look.card == 'filled' ? look.cardColor : null,
        borderRadius: BorderRadius.circular(look.radius),
        border: look.card == 'outline'
            ? Border.all(color: look.accent, width: 2)
            : null,
      ),
      child: child,
    );
  }
}

class _Copy extends StatelessWidget {
  const _Copy(
      {required this.item,
      required this.look,
      required this.scale,
      required this.sold});

  final Map<String, dynamic> item;
  final MenuLook look;
  final double scale;
  final bool sold;

  @override
  Widget build(BuildContext context) {
    final raw = '${item['name'] ?? ''}';
    final name = look.nameStyle == 'upper' ? raw.toUpperCase() : raw;
    final align = look.centered ? TextAlign.center : TextAlign.start;
    final calories = item['calories'];
    final allergens = item['allergens'];
    final title = Text(
      name,
      textAlign: align,
      style: TextStyle(
        color: look.nameStyle == 'banner' ? _onAccent(look.accent) : look.ink,
        fontSize: look.nameSize * scale,
        fontWeight: look.weight,
        letterSpacing: look.tracking,
        decoration: sold ? TextDecoration.lineThrough : null,
        decorationColor: look.muted,
      ),
    );
    return Column(
      crossAxisAlignment:
          look.centered ? CrossAxisAlignment.center : CrossAxisAlignment.start,
      children: [
        if (look.nameStyle == 'banner')
          Container(
            color: look.accent,
            padding: EdgeInsets.symmetric(
                horizontal: 10 * scale, vertical: 6 * scale),
            child: title,
          )
        else
          title,
        if (look.description && '${item['description'] ?? ''}'.isNotEmpty)
          Text(
            '${item['description']}',
            textAlign: align,
            maxLines: 3,
            overflow: TextOverflow.ellipsis,
            style:
                TextStyle(color: look.muted, fontSize: look.bodySize * scale),
          ),
        if (look.nutrition &&
            (calories is num || (allergens is List && allergens.isNotEmpty)))
          Text(
            [
              if (calories is num) '${calories.toInt()} kcal',
              if (allergens is List && allergens.isNotEmpty)
                allergens.join(', '),
            ].join(' · '),
            textAlign: align,
            style: TextStyle(
                color: look.muted, fontSize: look.bodySize * 0.86 * scale),
          ),
      ],
    );
  }
}

class _PriceMark extends StatelessWidget {
  const _PriceMark(
      {required this.item,
      required this.look,
      required this.scale,
      required this.sold});

  final Map<String, dynamic> item;
  final MenuLook look;
  final double scale;
  final bool sold;

  @override
  Widget build(BuildContext context) {
    final price = _cents(item['price_cents']);
    final currency = '${item['currency'] ?? 'GBP'}';
    final sale = _priced(item);
    final compare = _cents(item['compare_at_cents']);
    final offer = item['offer'] is Map
        ? Map<String, dynamic>.from(item['offer'] as Map)
        : null;
    final amount = _money(sale ?? price, currency);
    final onChip = _onAccent(look.accent);
    final label = Text(
      amount,
      style: TextStyle(
        color:
            look.price == 'chip' || look.price == 'banner' ? onChip : look.ink,
        fontSize: (look.priceSize > 0
                ? look.priceSize
                : (look.price == 'trailing' ? 22 : 16)) *
            scale,
        fontWeight: look.weight,
      ),
    );
    final extras = Column(
      crossAxisAlignment: CrossAxisAlignment.end,
      children: [
        if (sold)
          Text('Sold out',
              style: TextStyle(color: look.accent, fontSize: 14 * scale)),
        if (offer != null && '${offer['label'] ?? ''}'.isNotEmpty)
          Text('${offer['label']}',
              style: TextStyle(color: look.accent, fontSize: 14 * scale)),
        if (compare > price)
          Text(
            _money(compare, currency),
            style: TextStyle(
                color: look.muted,
                fontSize: 14 * scale,
                decoration: TextDecoration.lineThrough),
          ),
      ],
    );
    if (look.price == 'chip') {
      return Column(
        crossAxisAlignment: look.centered
            ? CrossAxisAlignment.center
            : CrossAxisAlignment.start,
        children: [
          Container(
            padding: EdgeInsets.symmetric(
                horizontal: 10 * scale, vertical: 4 * scale),
            decoration: BoxDecoration(
                color: look.accent, borderRadius: BorderRadius.circular(6)),
            child: label,
          ),
          extras,
        ],
      );
    }
    if (look.price == 'banner') {
      return Container(
        width: double.infinity,
        color: look.accent,
        padding:
            EdgeInsets.symmetric(horizontal: 10 * scale, vertical: 6 * scale),
        child: label,
      );
    }
    return Column(
        crossAxisAlignment: CrossAxisAlignment.end, children: [extras, label]);
  }
}

class _Photo extends StatelessWidget {
  const _Photo({
    required this.url,
    required this.height,
    required this.width,
    required this.radius,
    required this.circle,
    this.fit = BoxFit.cover,
  });

  final String url;
  final double height;
  final double width;
  final double radius;
  final bool circle;
  final BoxFit fit;

  @override
  Widget build(BuildContext context) {
    return ClipRRect(
      borderRadius: BorderRadius.circular(circle ? height : radius),
      child: Image.network(
        url,
        width: circle ? height : width,
        height: height,
        fit: fit,
        gaplessPlayback: true,
        errorBuilder: (_, __, ___) =>
            SizedBox(width: circle ? height : width, height: height),
      ),
    );
  }
}

int _cents(dynamic value) => value is num ? value.round() : 0;

int? _priced(Map<String, dynamic> item) {
  final offer = item['offer'];
  if (offer is! Map) return null;
  return _sale(_cents(item['price_cents']), Map<String, dynamic>.from(offer));
}

int? _sale(int price, Map<String, dynamic> offer) {
  final amount = offer['amount'];
  if (amount is! num) return null;
  switch (offer['kind']) {
    case 'percent':
      return (price * (100 - amount.round()) / 100).round();
    case 'amount':
      final next = price - amount.round();
      return next < 0 ? 0 : next;
    default:
      return null;
  }
}

class _BoardArt extends StatelessWidget {
  const _BoardArt(
      {required this.element, required this.look, required this.scale});

  final Map<String, dynamic> element;
  final MenuLook look;
  final double scale;

  @override
  Widget build(BuildContext context) {
    final kind = '${element['kind']}';
    if (kind == 'line') {
      final thick = math.max(
          1.0,
          (_num(element['stroke_width'], 0) > 0
                  ? _num(element['stroke_width'], 0)
                  : 2) *
              scale);
      final ink = _hex(
          '${element['stroke'] ?? ''}'.isNotEmpty
              ? element['stroke']
              : element['color'],
          look.ink);
      return Center(
        child: DecoratedBox(
          decoration: _paintBox(element, ink, 0, scale),
          child: SizedBox(height: thick, width: double.infinity),
        ),
      );
    }
    final fill = _hex(element['color'], look.accent);
    final shape = '${element['shape'] ?? ''}';
    final strokeW = _num(element['stroke_width'], 0) * scale;
    final strokeRaw = '${element['stroke'] ?? ''}';
    final border = strokeW > 0 && strokeRaw.isNotEmpty
        ? Border.all(color: _hex(element['stroke'], fill), width: strokeW)
        : null;
    final radius = _num(element['radius'], 0) > 0
        ? _num(element['radius'], 0) * scale
        : shape == 'round'
            ? 18 * scale
            : 0.0;
    final url = '${element['image_url'] ?? ''}';
    final fit =
        '${element['fit']}' == 'contain' ? BoxFit.contain : BoxFit.cover;
    final boxShape = shape == 'circle' ? BoxShape.circle : BoxShape.rectangle;
    final painted = '${element['color'] ?? ''}';
    final to = '${element['fill_to'] ?? ''}';
    final face =
        kind == 'image' && url.isNotEmpty && painted.isEmpty && to.isEmpty
            ? Colors.transparent
            : fill;
    return Stack(
      fit: StackFit.expand,
      children: [
        DecoratedBox(
          decoration: _paintBox(element, face, radius, scale,
              shape: boxShape, border: border),
        ),
        if (kind == 'image' && url.isNotEmpty)
          ClipRRect(
            borderRadius: shape == 'circle'
                ? BorderRadius.circular(999)
                : BorderRadius.circular(radius),
            child: Image.network(url,
                fit: fit,
                errorBuilder: (_, __, ___) => const SizedBox.shrink()),
          ),
      ],
    );
  }
}

BoxDecoration _paintBox(
  Map el,
  Color fill,
  double radius,
  double scale, {
  BoxShape shape = BoxShape.rectangle,
  Border? border,
  bool shadow = true,
}) {
  final to = '${el['fill_to'] ?? ''}';
  final ang = _num(el['fill_angle'], 0) * math.pi / 180;
  final gradient = to.isNotEmpty
      ? LinearGradient(
          begin: Alignment(-math.cos(ang), -math.sin(ang)),
          end: Alignment(math.cos(ang), math.sin(ang)),
          colors: [fill, _hex(to, fill)],
        )
      : null;
  List<BoxShadow>? shadows;
  final sh = el['shadow'];
  if (shadow && sh is Map) {
    final blur = _num(sh['blur'], 0);
    final dx = _num(sh['x'], 0);
    final dy = _num(sh['y'], 0);
    final col = '${sh['color'] ?? ''}';
    if (col.isNotEmpty && (blur > 0 || dx != 0 || dy != 0)) {
      shadows = [
        BoxShadow(
          color: _hex(col, Colors.black),
          offset: Offset(dx * scale, dy * scale),
          blurRadius: blur.clamp(0, 24) * scale,
        ),
      ];
    }
  }
  return BoxDecoration(
    color: gradient == null ? fill : null,
    gradient: gradient,
    borderRadius: shape == BoxShape.circle
        ? null
        : (radius > 0 ? BorderRadius.circular(radius) : null),
    shape: shape,
    border: border,
    boxShadow: shadows,
  );
}

Widget _shadowBox(Map el, double scale, Widget child) {
  final shadows = _paintBox(el, Colors.transparent, 0, scale).boxShadow;
  if (shadows == null || shadows.isEmpty) return child;
  return DecoratedBox(
      decoration: BoxDecoration(boxShadow: shadows), child: child);
}

Widget _layerChrome(Map<dynamic, dynamic> el, Widget child) {
  final rot = _num(el['rotation'], 0);
  if (rot != 0) {
    child = Transform.rotate(angle: rot * math.pi / 180, child: child);
  }
  final opacity = _num(el['opacity'], 0);
  if (opacity > 0 && opacity < 100) {
    child = ColorFiltered(
      colorFilter: ColorFilter.mode(
          Color.fromRGBO(255, 255, 255, opacity / 100), BlendMode.modulate),
      child: child,
    );
  }
  return child;
}

String _money(int cents, String currency) {
  final text = (cents / 100).toStringAsFixed(2);
  switch (currency) {
    case 'GBP':
      return '£$text';
    case 'USD':
      return '\$$text';
    case 'EUR':
      return '€$text';
    default:
      return '$text $currency';
  }
}

Color _hex(dynamic value, Color fallback) {
  final raw = '$value'.trim();
  if (raw.startsWith('#') && (raw.length == 7 || raw.length == 9)) {
    final n = int.tryParse(raw.substring(1), radix: 16);
    if (n == null) return fallback;
    if (raw.length == 7) return Color(0xFF000000 | n);
    final rgb = n >> 8;
    final alpha = n & 0xFF;
    return Color((alpha << 24) | rgb);
  }
  return fallback;
}

double _px(dynamic value, double fallback) {
  if (value is num && value > 0) return value.toDouble();
  return fallback;
}

double _num(dynamic value, double fallback) =>
    value is num ? value.toDouble() : fallback;

FontWeight _weight(dynamic value, [FontWeight fallback = FontWeight.w600]) {
  switch ('$value') {
    case 'regular':
      return FontWeight.w400;
    case 'medium':
      return FontWeight.w500;
    case 'bold':
      return FontWeight.w700;
    default:
      return fallback;
  }
}

String _choice(dynamic value, Set<String> allowed, String fallback) {
  final text = '$value';
  return allowed.contains(text) ? text : fallback;
}

/// Dark text on a light accent, light text on a dark one.
Color _onAccent(Color accent) {
  final luma = accent.r * 0.299 + accent.g * 0.587 + accent.b * 0.114;
  return luma > 0.6 ? const Color(0xFF1A1A1A) : Colors.white;
}
