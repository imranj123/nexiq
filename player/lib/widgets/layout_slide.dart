import 'dart:async';
import 'dart:io';

import 'package:flutter/material.dart';

import 'clock_face.dart';
import 'menu_board.dart';
import 'weather_face.dart';

/// Paints layout zones, including clock/text/weather widgets.
class LayoutSlide extends StatelessWidget {
  const LayoutSlide({super.key, required this.layout});

  final Map<String, dynamic> layout;

  @override
  Widget build(BuildContext context) {
    final zones = [..._zones(layout['zones'])]
      ..sort((a, b) => a.zIndex.compareTo(b.zIndex));
    return ColoredBox(
      color: Colors.black,
      child: LayoutBuilder(
        builder: (context, constraints) {
          final w = constraints.maxWidth;
          final h = constraints.maxHeight;
          return Stack(
            fit: StackFit.expand,
            children: [
              for (final zone in zones)
                Positioned(
                  left: w * zone.x / 100,
                  top: h * zone.y / 100,
                  width: w * zone.w / 100,
                  height: h * zone.h / 100,
                  child: _ZoneView(zone: zone),
                ),
            ],
          );
        },
      ),
    );
  }
}

class _Zone {
  const _Zone({
    required this.name,
    required this.x,
    required this.y,
    required this.w,
    required this.h,
    required this.zIndex,
    required this.color,
    required this.fit,
    this.widget,
    this.mediaUrl,
    this.mediaKind,
    this.playlistTitle,
    this.playlistItems = const [],
  });

  final String name;
  final double x;
  final double y;
  final double w;
  final double h;
  final int zIndex;
  final Color color;
  final BoxFit fit;
  final Map<String, dynamic>? widget;
  final String? mediaUrl;
  final String? mediaKind;
  final String? playlistTitle;
  final List<Map<String, dynamic>> playlistItems;
}

List<_Zone> _zones(dynamic raw) {
  if (raw is! List) return const [];
  return [
    for (final item in raw)
      if (item is Map)
        _Zone(
          name: '${item['name'] ?? ''}',
          x: _num(item['x']),
          y: _num(item['y']),
          w: _num(item['w'], fallback: 100),
          h: _num(item['h'], fallback: 100),
          zIndex: _num(item['z_index']).toInt(),
          color: _color(item['background_color']),
          fit: _fit(item['fit_mode']),
          widget: item['widget'] is Map
              ? Map<String, dynamic>.from(item['widget'] as Map)
              : null,
          mediaUrl: _map(item['media'])?['url'] as String?,
          mediaKind: _map(item['media'])?['kind'] as String?,
          playlistTitle: _map(item['playlist'])?['name'] as String?,
          playlistItems: _playlistItems(_map(item['playlist'])),
        ),
  ];
}

Map<String, dynamic>? _map(dynamic value) {
  if (value is Map) return Map<String, dynamic>.from(value);
  return null;
}

double _num(dynamic value, {double fallback = 0}) {
  if (value is num) return value.toDouble();
  return fallback;
}

Color _color(dynamic value) {
  final raw = '$value'.trim();
  if (raw.startsWith('#') && raw.length == 7) {
    final n = int.tryParse(raw.substring(1), radix: 16);
    if (n != null) return Color(0xFF000000 | n);
  }
  return Colors.black;
}

BoxFit _fit(dynamic value) {
  switch ('$value') {
    case 'cover':
      return BoxFit.cover;
    case 'fill':
      return BoxFit.fill;
    default:
      return BoxFit.contain;
  }
}

List<Map<String, dynamic>> _playlistItems(Map<String, dynamic>? playlist) {
  final items = playlist?['items'];
  if (items is! List) return const [];
  return [
    for (final item in items)
      if (item is Map && ('${item['url'] ?? item['path'] ?? ''}').isNotEmpty)
        Map<String, dynamic>.from(item),
  ];
}

class _ZoneView extends StatelessWidget {
  const _ZoneView({required this.zone});

  final _Zone zone;

  @override
  Widget build(BuildContext context) {
    final widget = zone.widget;
    final type = '${widget?['type'] ?? ''}';
    final config = _map(widget?['config']) ?? const <String, dynamic>{};
    Widget child;
    if (type == 'clock') {
      child = const ClockFace();
    } else if (type == 'text') {
      child = _Label('${config['text'] ?? widget?['name'] ?? ''}');
    } else if (type == 'weather') {
      final place = '${config['location'] ?? ''}'.trim();
      child = WeatherFace(
        place: place.isNotEmpty ? place : '${widget?['name'] ?? ''}',
      );
    } else if (type == 'menu') {
      final menu = _map(config['menu']);
      child = menu == null
          ? _Label('${widget?['name'] ?? 'Menu'}', faint: true)
          : MenuBoard(menu: menu);
    } else if (type == 'rss' || type == 'webpage') {
      child = _Label('${config['url'] ?? widget?['name'] ?? type}');
    } else if (zone.mediaUrl != null && zone.mediaUrl!.isNotEmpty) {
      child = Image.network(
        zone.mediaUrl!,
        fit: zone.fit,
        gaplessPlayback: true,
        errorBuilder: (_, __, ___) => _Label(zone.name),
      );
    } else if (zone.playlistItems.isNotEmpty) {
      child = _ZonePlaylist(
        items: zone.playlistItems,
        fit: zone.fit,
        fallback: zone.playlistTitle ?? zone.name,
      );
    } else if ((zone.playlistTitle ?? '').isNotEmpty) {
      child = _Label(zone.playlistTitle!);
    } else {
      child = _Label(zone.name, faint: true);
    }
    return ColoredBox(color: zone.color, child: child);
  }
}

/// Plays a zone's playlist in place. The layout around it stays put, so a
/// menu on the other side does not restart each time the picture changes.
class _ZonePlaylist extends StatefulWidget {
  const _ZonePlaylist(
      {required this.items, required this.fit, required this.fallback});

  final List<Map<String, dynamic>> items;
  final BoxFit fit;
  final String fallback;

  @override
  State<_ZonePlaylist> createState() => _ZonePlaylistState();
}

class _ZonePlaylistState extends State<_ZonePlaylist> {
  int _index = 0;
  Timer? _timer;

  @override
  void initState() {
    super.initState();
    _arm();
  }

  @override
  void didUpdateWidget(_ZonePlaylist old) {
    super.didUpdateWidget(old);
    if (_signature(old.items) != _signature(widget.items)) {
      _index = 0;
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
    if (widget.items.length < 2) return;
    var ms = (widget.items[_index]['duration_ms'] as num?)?.toInt() ?? 10000;
    if (ms < 1000) ms = 1000;
    if (ms > 86400000) ms = 86400000;
    _timer = Timer(Duration(milliseconds: ms), () {
      if (!mounted) return;
      setState(() => _index = (_index + 1) % widget.items.length);
      _arm();
    });
  }

  @override
  Widget build(BuildContext context) {
    final item = widget.items[_index.clamp(0, widget.items.length - 1)];
    final path = '${item['path'] ?? ''}';
    final url = '${item['url'] ?? ''}';
    final ImageProvider<Object>? image;
    if (path.isNotEmpty) {
      image = FileImage(File(path));
    } else if (url.isNotEmpty) {
      image = NetworkImage(url);
    } else {
      image = null;
    }
    if (image == null || item['kind'] == 'video') {
      return _Label(widget.fallback);
    }
    return Image(
      image: image,
      fit: widget.fit,
      gaplessPlayback: true,
      errorBuilder: (_, __, ___) => _Label(widget.fallback),
    );
  }
}

String _signature(List<Map<String, dynamic>> items) => items
    .map((item) => '${item['path']}|${item['url']}|${item['duration_ms']}')
    .join('\n');

class _Label extends StatelessWidget {
  const _Label(this.text, {this.faint = false});

  final String text;
  final bool faint;

  @override
  Widget build(BuildContext context) {
    return Center(
      child: Padding(
        padding: const EdgeInsets.all(24),
        child: Text(
          text,
          textAlign: TextAlign.center,
          style: TextStyle(
            color: Colors.white.withValues(alpha: faint ? 0.35 : 0.92),
            fontSize: 28,
            fontWeight: FontWeight.w500,
          ),
        ),
      ),
    );
  }
}
