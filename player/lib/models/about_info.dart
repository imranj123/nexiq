/// The box, for Settings > General > About (nexiqd's player state `about`).
class AboutInfo {
  const AboutInfo({
    this.model = '',
    this.osVersion = '',
    this.storageFreeMb,
    this.storageTotalMb,
    this.memoryUsedMb,
    this.memoryTotalMb,
    this.wifiSsid = '',
    this.wifiSignal,
    this.ip = '',
    this.mac = '',
    this.bluetooth = '',
  });

  final String model;
  final String osVersion;
  final int? storageFreeMb;
  final int? storageTotalMb;
  final int? memoryUsedMb;
  final int? memoryTotalMb;
  final String wifiSsid;
  final int? wifiSignal;
  final String ip;
  final String mac;

  /// The Bluetooth adapter's address; empty on a box without one.
  final String bluetooth;

  static AboutInfo? tryParse(Object? raw) {
    if (raw is! Map) return null;
    final m = Map<String, dynamic>.from(raw);
    final wifi = m['wifi'] is Map
        ? Map<String, dynamic>.from(m['wifi'] as Map)
        : const <String, dynamic>{};
    String str(Map<String, dynamic> j, String k) =>
        j[k] is String ? (j[k] as String).trim() : '';
    int? intOf(Map<String, dynamic> j, String k) =>
        j[k] is num ? (j[k] as num).toInt() : null;
    return AboutInfo(
      model: str(m, 'model'),
      osVersion: str(m, 'os_version'),
      storageFreeMb: intOf(m, 'storage_free_mb'),
      storageTotalMb: intOf(m, 'storage_total_mb'),
      memoryUsedMb: intOf(m, 'memory_used_mb'),
      memoryTotalMb: intOf(m, 'memory_total_mb'),
      wifiSsid: str(wifi, 'ssid'),
      wifiSignal: intOf(wifi, 'signal'),
      ip: str(wifi, 'ip'),
      mac: str(wifi, 'mac'),
      bluetooth: str(m, 'bluetooth'),
    );
  }

  static String _size(int mb) =>
      mb >= 1024 ? '${(mb / 1024).toStringAsFixed(1)} GB' : '$mb MB';

  /// Label and value for each row the page shows; unknown ones are left out.
  List<(String, String)> rows() => [
        if (model.isNotEmpty) ('Model', model),
        if (osVersion.isNotEmpty) ('NEXIQ OS', osVersion),
        if (storageFreeMb != null && storageTotalMb != null)
          (
            'Storage',
            '${_size(storageFreeMb!)} free of ${_size(storageTotalMb!)}'
          ),
        if (memoryUsedMb != null && memoryTotalMb != null)
          (
            'Memory',
            '${_size(memoryUsedMb!)} used of ${_size(memoryTotalMb!)}'
          ),
        if (wifiSsid.isNotEmpty)
          ('Wi-Fi', wifiSignal != null ? '$wifiSsid · $wifiSignal%' : wifiSsid),
        if (ip.isNotEmpty) ('IP Address', ip),
        if (mac.isNotEmpty) ('Wi-Fi Address', mac),
        ('Bluetooth', bluetooth.isEmpty ? 'Not available' : bluetooth),
      ];
}
