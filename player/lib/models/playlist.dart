class PlaylistItem {
  const PlaylistItem({
    required this.durationSec,
    required this.kind,
    this.assetId,
    this.url,
    this.path,
    this.layout,
  });

  final String? assetId;
  final int durationSec;
  final String kind;
  final String? url;

  /// The cached file on this device, when nexiqd has it.
  final String? path;
  final Map<String, dynamic>? layout;

  bool get isVideo => kind == 'video';

  String? get title => layout?['title'] as String?;
  String? get subtitle => layout?['subtitle'] as String?;

  factory PlaylistItem.fromJson(Map<String, dynamic> json) {
    return PlaylistItem(
      assetId: json['asset_id'] as String?,
      durationSec: json['duration_sec'] as int? ?? 10,
      kind: json['kind'] as String? ?? 'layout',
      url: json['url'] as String?,
      layout: json['layout'] as Map<String, dynamic>?,
    );
  }
}
