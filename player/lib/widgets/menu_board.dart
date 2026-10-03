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
            children: [
              for (final el in elements)
                Positioned(
                  left: _pct(el['x']) / 100 * w,
                  top: _pct(el['y']) / 100 * h,
                  width: _pct(el['w'], 20) / 100 * w,
                  height: _pct(el['h'], 12) / 100 * h,
                  child: _Enter(
                    kind: '${el['enter'] ?? 'none'}',
                    delayMs:
                        el['delay'] is num ? (el['delay'] as num).round() : 0,
                    child: _Piece(
                        element: el, menu: menu, look: look, scale: scale),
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
      {required this.kind, required this.delayMs, required this.child});

  final String kind;
  final int delayMs;
  final Widget child;

  @override
  State<_Enter> createState() => _EnterState();
}

class _EnterState extends State<_Enter> with SingleTickerProviderStateMixin {
  late final AnimationController _play;

  @override
  void initState() {
    super.initState();
    _play = AnimationController(
        vsync: this, duration: const Duration(milliseconds: 700));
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
        final t = Curves.easeOutCubic.transform(_play.value);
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
        return _ProductBlock(
            menu: menu, look: look, scale: scale, color: color, size: size);
      case 'badge':
        return Align(
          alignment: Alignment.centerLeft,
          child: DecoratedBox(
            decoration: BoxDecoration(
                color: color, borderRadius: BorderRadius.circular(999)),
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
        return ColoredBox(
          color: color,
          child: Align(
            alignment: Alignment.centerLeft,
            child: Padding(
              padding: EdgeInsets.symmetric(horizontal: 16 * scale),
              child: Text(text,
                  style: TextStyle(
                      color: _onAccent(color),
                      fontSize: size * 0.55,
                      fontWeight: FontWeight.w800,
                      letterSpacing: 1.2)),
            ),
          ),
        );
      default:
        return Align(
          alignment: Alignment.centerLeft,
          child: Text(text,
              style: TextStyle(
                  color: color,
                  fontSize: size,
                  fontWeight: FontWeight.w800,
                  height: 1.05)),
        );
    }
  }
}

class _ProductBlock extends StatelessWidget {
  const _ProductBlock(
      {required this.menu,
      required this.look,
      required this.scale,
      required this.color,
      required this.size});

  final Map<String, dynamic> menu;
  final MenuLook look;
  final double scale;
  final Color color;
  final double size;

  @override
  Widget build(BuildContext context) {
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
        final sold = item['sold_out'] == true;
        final price = _cents(item['price_cents']);
        final sale = _priced(item);
        final image = '${item['image_url'] ?? ''}';
        rows.add(Padding(
          padding: EdgeInsets.symmetric(vertical: 3 * scale),
          child: Row(
            children: [
              if (look.photos && image.isNotEmpty) ...[
                _Photo(
                    url: image,
                    height: size * 0.7,
                    width: size * 0.7,
                    radius: 1000,
                    circle: true),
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
      photo: _choice(style['photo'],
          const {'left', 'top', 'circle', 'wide', 'none'}, base.photo),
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

class _Product extends StatelessWidget {
  const _Product({required this.item, required this.look, required this.scale});

  final Map<String, dynamic> item;
  final MenuLook look;
  final double scale;

  @override
  Widget build(BuildContext context) {
    final sold = item['sold_out'] == true;
    final image = '${item['image_url'] ?? item['motion_url'] ?? ''}';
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
  });

  final String url;
  final double height;
  final double width;
  final double radius;
  final bool circle;

  @override
  Widget build(BuildContext context) {
    return ClipRRect(
      borderRadius: BorderRadius.circular(circle ? height : radius),
      child: Image.network(
        url,
        width: circle ? height : width,
        height: height,
        fit: BoxFit.cover,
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
  if (raw.startsWith('#') && raw.length == 7) {
    final n = int.tryParse(raw.substring(1), radix: 16);
    if (n != null) return Color(0xFF000000 | n);
  }
  return fallback;
}

double _px(dynamic value, double fallback) {
  if (value is num && value > 0) return value.toDouble();
  return fallback;
}

double _num(dynamic value, double fallback) =>
    value is num ? value.toDouble() : fallback;

FontWeight _weight(dynamic value) {
  switch ('$value') {
    case 'regular':
      return FontWeight.w400;
    case 'medium':
      return FontWeight.w500;
    case 'bold':
      return FontWeight.w700;
    default:
      return FontWeight.w600;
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
