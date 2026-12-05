/// Update progress reported by nexiqd, when the player state includes it.
///
/// Absent or `idle` means no update. An `offered` phase is the setup prompt.
class OtaStatus {
  const OtaStatus({
    required this.phase,
    this.version = '',
    this.progress,
    this.mandatory = false,
    this.error = '',
    this.changelog = const [],
  });

  /// `idle`, `offered`, `downloading`, `verifying`, `deferred`,
  /// `installing`, `reboot_pending` or `confirming` (nexiqd's
  /// internal/ota). A finished update (`succeeded`, `failed`,
  /// `rolled_back`, `cancelled`) is not shown.
  final String phase;
  final String version;
  final double? progress;
  final bool mandatory;
  final String error;
  final List<String> changelog;

  bool get showsProgress =>
      phase == 'downloading' || phase == 'verifying' || phase == 'installing';

  /// Whether the update is over: nothing to show for it.
  bool get finished =>
      phase == 'succeeded' ||
      phase == 'failed' ||
      phase == 'rolled_back' ||
      phase == 'cancelled';

  static OtaStatus? tryParse(Object? raw) {
    if (raw is! Map) return null;
    final map = Map<String, dynamic>.from(raw);
    final phase = (map['phase'] as String? ?? '').trim().toLowerCase();
    if (phase.isEmpty) return null;
    final progress = map['progress'];
    return OtaStatus(
      phase: phase,
      version: map['version'] as String? ?? '',
      progress: progress is num
          ? progress.toDouble().clamp(0.0, 1.0).toDouble()
          : null,
      mandatory: map['mandatory'] as bool? ?? false,
      error: map['error'] as String? ?? map['error_code'] as String? ?? '',
      changelog: _changelog(map['changelog']),
    );
  }

  static List<String> _changelog(Object? raw) {
    if (raw is String) {
      return [
        for (final line in raw.split('\n'))
          if (line.trim().isNotEmpty) line.trim(),
      ];
    }
    if (raw is List) {
      return [
        for (final item in raw)
          if (item is String && item.trim().isNotEmpty) item.trim(),
      ];
    }
    return const [];
  }
}

/// Whether the update screen should replace what is on the TV.
///
/// Content keeps playing while an update downloads, verifies or waits for
/// its install window, mandatory or not: a screen goes dark only while the
/// update installs and the box restarts. When nothing is playing, the
/// update screen shows its progress.
bool otaTakesOver(OtaStatus? ota, {required bool screenBusy}) {
  if (ota == null || ota.phase.isEmpty || ota.phase == 'idle') return false;
  if (ota.finished || ota.phase == 'deferred') return false;
  if (ota.phase == 'installing' ||
      ota.phase == 'reboot_pending' ||
      ota.phase == 'confirming') {
    return true;
  }
  return !screenBusy;
}

/// Whether content that keeps playing through an update says one is coming:
/// while it downloads and is checked, before [otaTakesOver] takes the screen.
bool otaDownloadShown(OtaStatus ota) =>
    ota.phase == 'downloading' || ota.phase == 'verifying';

/// The words for that, with how far the download is when the box says.
String otaDownloadLabel(OtaStatus ota) {
  if (ota.phase == 'verifying') return 'Checking update';
  final p = ota.progress;
  return p == null
      ? 'Downloading update'
      : 'Downloading update · ${(p * 100).round()}%';
}
