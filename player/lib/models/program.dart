import 'dart:convert';

import 'playlist.dart';

/// One slide the player shows, with what proof of play reports about it.
class Slide {
  const Slide({
    required this.item,
    required this.durationMs,
    this.playlistId,
    this.itemId,
    this.layoutId,
    this.assetId,
  });

  /// What the slide widgets draw.
  final PlaylistItem item;
  final int durationMs;
  final String? playlistId;
  final String? itemId;
  final String? layoutId;
  final String? assetId;
}

/// What nexiqd says to play now: a target (a playlist or a layout) and the
/// content it needs, from its `program` events. Asset URLs point at the
/// daemon's cache on 127.0.0.1.
class Program {
  const Program({
    required this.manifestVersion,
    required this.kind,
    required this.ref,
    required this.playlists,
    required this.layouts,
    required this.widgets,
    required this.assets,
  });

  static const none = Program(
    manifestVersion: 0,
    kind: 'none',
    ref: '',
    playlists: {},
    layouts: {},
    widgets: {},
    assets: {},
  );

  final int manifestVersion;
  final String kind;
  final String ref;
  final Map<String, dynamic> playlists;
  final Map<String, dynamic> layouts;
  final Map<String, dynamic> widgets;
  final Map<String, dynamic> assets;

  factory Program.fromJson(Map<String, dynamic> json) {
    final target = json['target'];
    Map<String, dynamic> map(Object? v) =>
        v is Map ? Map<String, dynamic>.from(v) : <String, dynamic>{};
    return Program(
      manifestVersion: (json['manifest_version'] as num?)?.toInt() ?? 0,
      kind: target is Map ? '${target['kind'] ?? 'none'}' : 'none',
      ref: target is Map ? '${target['ref'] ?? ''}' : '',
      playlists: map(json['playlists']),
      layouts: map(json['layouts']),
      widgets: map(json['widgets']),
      assets: map(json['assets']),
    );
  }

  Map<String, dynamic>? _asset(Object? id) {
    final a = assets['$id'];
    return a is Map ? Map<String, dynamic>.from(a) : null;
  }

  /// The slides to cycle through, in order.
  List<Slide> slides() {
    switch (kind) {
      case 'playlist':
        final pl = playlists[ref];
        if (pl is! Map) return const [];
        final items = pl['items'];
        if (items is! List) return const [];
        final out = <Slide>[];
        for (final raw in items) {
          if (raw is! Map) continue;
          final ms = ((raw['duration_ms'] as num?)?.toInt() ?? 10000)
              .clamp(1000, 86400000);
          final assetId = raw['asset'] as String?;
          final asset = _asset(assetId);
          final kind = '${raw['kind'] ?? 'layout'}';
          final item = assetId != null && assetId.isNotEmpty
              ? PlaylistItem(
                  durationSec: ms ~/ 1000,
                  kind: kind,
                  assetId: assetId,
                  url: asset?['url'] as String?,
                  path: asset?['path'] as String?,
                )
              : PlaylistItem(
                  durationSec: ms ~/ 1000,
                  kind: 'layout',
                  layout: raw['slide'] is Map
                      ? Map<String, dynamic>.from(raw['slide'] as Map)
                      : null,
                );
          out.add(Slide(
            item: item,
            durationMs: ms,
            playlistId: ref,
            itemId: raw['item_id'] as String?,
            assetId: assetId,
          ));
        }
        return out;
      case 'layout':
        final layout = layouts[ref];
        if (layout is! Map) return const [];
        return [
          Slide(
            item: PlaylistItem(
              durationSec: 15,
              kind: 'layout',
              layout: _expandLayout(Map<String, dynamic>.from(layout)),
            ),
            durationMs: 15000,
            layoutId: ref,
          ),
        ];
    }
    return const [];
  }

  /// The layout as the slide widgets read it: zones with their widget,
  /// media or playlist inlined.
  Map<String, dynamic> _expandLayout(Map<String, dynamic> layout) {
    final zones = <Map<String, dynamic>>[];
    for (final raw in (layout['zones'] as List? ?? const [])) {
      if (raw is! Map) continue;
      final zone = <String, dynamic>{
        'id': raw['id'],
        'name': raw['name'] ?? '',
        'x': raw['x'],
        'y': raw['y'],
        'w': raw['w'],
        'h': raw['h'],
        'z_index': raw['z'] ?? 0,
        'fit_mode': raw['fit'],
        'background_color': raw['background'],
      };
      final content = raw['content'];
      final ref = content is Map ? content['ref'] : null;
      switch (content is Map ? content['kind'] : null) {
        case 'widget':
          final w = widgets['$ref'];
          if (w is Map) {
            zone['widget'] = _withMenuImages(Map<String, dynamic>.from(w));
          }
        case 'media':
          final a = _asset(ref);
          if (a != null) zone['media'] = {'url': a['url'], 'kind': a['kind']};
        case 'playlist':
          final pl = playlists['$ref'];
          if (pl is Map) {
            zone['playlist'] = {
              'name': pl['name'],
              'items': [
                for (final it in (pl['items'] as List? ?? const []))
                  if (it is Map && _asset(it['asset']) != null)
                    {
                      'url': _asset(it['asset'])!['url'],
                      'path': _asset(it['asset'])!['path'],
                      'kind': _asset(it['asset'])!['kind'],
                      'duration_ms':
                          (it['duration_ms'] as num?)?.toInt() ?? 10000,
                    },
              ],
            };
          }
      }
      zones.add(zone);
    }
    return {
      'id': ref,
      'name': layout['name'],
      'title': layout['name'],
      'template': layout['template'],
      'zones': zones,
    };
  }

  /// A menu widget's pictures come from the assets the screen already cached.
  Map<String, dynamic> _withMenuImages(Map<String, dynamic> widget) {
    if (widget['type'] != 'menu') return widget;
    final config = widget['config'];
    if (config is! Map) return widget;
    final menu = config['menu'];
    if (menu is! Map) return widget;
    final sections = <Map<String, dynamic>>[];
    for (final raw in (menu['sections'] as List? ?? const [])) {
      if (raw is! Map) continue;
      final items = <Map<String, dynamic>>[];
      for (final item in (raw['items'] as List? ?? const [])) {
        if (item is! Map) continue;
        final next = Map<String, dynamic>.from(item);
        final image = _asset(item['media_id']);
        if (image != null) next['image_url'] = image['url'];
        final motion = _asset(item['motion_id']);
        if (motion != null) next['motion_url'] = motion['url'];
        items.add(next);
      }
      sections.add({
        'name': raw['name'] ?? '',
        'items': items,
      });
    }
    return {
      ...widget,
      'config': {
        ...Map<String, dynamic>.from(config),
        'menu': {
          'name': menu['name'] ?? widget['name'] ?? '',
          'style': menu['style'] is Map
              ? _withPartImages(menu['style'])
              : menu['style'],
          'sections': sections,
        },
      },
    };
  }

  Map<String, dynamic> _withPartImages(dynamic style) {
    if (style is! Map) return {};
    final next = Map<String, dynamic>.from(style);
    final elements = style['elements'];
    if (elements is! List) return next;
    next['elements'] = [
      for (final raw in elements)
        if (raw is Map) _elementImages(Map<String, dynamic>.from(raw)) else raw,
    ];
    return next;
  }

  Map<String, dynamic> _elementImages(Map<String, dynamic> element) {
    final next = Map<String, dynamic>.from(element);
    final asset = _asset(element['media_id']);
    if (asset != null && asset['url'] != null) next['image_url'] = asset['url'];
    final parts = element['parts'];
    if (parts is! List) return next;
    next['parts'] = [
      for (final raw in parts)
        if (raw is Map) _partImage(Map<String, dynamic>.from(raw)) else raw,
    ];
    return next;
  }

  Map<String, dynamic> _partImage(Map<String, dynamic> part) {
    final asset = _asset(part['media_id']);
    if (asset != null && asset['url'] != null) part['image_url'] = asset['url'];
    return part;
  }

  /// Changes whenever what is on screen would. A video's cached path counts:
  /// the screen can only play it from the file, which arrives after the
  /// playlist does.
  String get signature => jsonEncode([
        kind,
        ref,
        for (final s in slides())
          [
            s.itemId,
            s.item.url,
            s.durationMs,
            s.item.layout,
            if (s.item.isVideo) s.item.path,
          ],
      ]);
}
