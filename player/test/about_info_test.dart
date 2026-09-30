import 'package:flutter_test/flutter_test.dart';
import 'package:nexiq_player/models/about_info.dart';
import 'package:nexiq_player/models/player_state.dart';

void main() {
  test('the About page lists the box, in plain words', () {
    final s = PlayerState.fromJson(const {
      'device_id': 'jqn5pp5yww2rvq357s6m',
      'about': {
        'model': 'Raspberry Pi 3 Model B Plus Rev 1.3',
        'os_version': '0.0.9',
        'daemon_version': '0.0.9',
        'storage_free_mb': 12465,
        'storage_total_mb': 12800,
        'memory_used_mb': 232,
        'memory_total_mb': 855,
        'wifi': {
          'ssid': 'SLT-Fiber-2.4G',
          'signal': 78,
          'ip': '192.168.1.8',
          'mac': 'b8:27:eb:23:1c:74'
        },
        'bluetooth': 'B8:27:EB:DC:E3:8B',
      },
    });
    expect(s.about!.rows(), [
      ('Model', 'Raspberry Pi 3 Model B Plus Rev 1.3'),
      ('NEXIQ OS', '0.0.9'),
      ('Storage', '12.2 GB free of 12.5 GB'),
      ('Memory', '232 MB used of 855 MB'),
      ('Wi-Fi', 'SLT-Fiber-2.4G · 78%'),
      ('IP Address', '192.168.1.8'),
      ('Wi-Fi Address', 'b8:27:eb:23:1c:74'),
      ('Bluetooth', 'B8:27:EB:DC:E3:8B'),
    ]);
  });

  test('what the box does not know is left out; no Bluetooth says so', () {
    final a = AboutInfo.tryParse(const {'os_version': '0.0.9'})!;
    expect(a.rows(), [('NEXIQ OS', '0.0.9'), ('Bluetooth', 'Not available')]);
    expect(AboutInfo.tryParse(null), isNull);
    expect(PlayerState.fromJson(const {}).about, isNull);
  });
}
