/// A command nexiqd passes to the player (`command` events): identify,
/// refresh or display_power.
class PlayerCommand {
  const PlayerCommand(this.name, [this.args = const {}]);

  final String name;
  final Map<String, dynamic> args;

  factory PlayerCommand.fromJson(Map<String, dynamic> json) {
    final args = json['args'];
    return PlayerCommand(
      json['name'] as String? ?? '',
      args is Map ? Map<String, dynamic>.from(args) : const {},
    );
  }
}

/// A play the player reports for proof of play.
class PlayRecord {
  const PlayRecord({
    required this.startedAt,
    required this.durationMs,
    this.outcome = 'played',
    this.playlistId,
    this.itemId,
    this.layoutId,
    this.assetId,
  });

  final DateTime startedAt;
  final int durationMs;
  final String outcome;
  final String? playlistId;
  final String? itemId;
  final String? layoutId;
  final String? assetId;

  Map<String, dynamic> toJson() => {
        'started_at': startedAt.toUtc().toIso8601String(),
        'duration_ms': durationMs,
        'outcome': outcome,
        if (playlistId != null) 'playlist_id': playlistId,
        if (itemId != null) 'item_id': itemId,
        if (layoutId != null) 'layout_id': layoutId,
        if (assetId != null) 'asset_id': assetId,
      };
}
