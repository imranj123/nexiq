import 'package:flutter_test/flutter_test.dart';
import 'package:nexiq_player/models/link_status.dart';

// Every start showed "No Internet" for the seconds Wi-Fi and the cloud take to
// come up. It shows only once the box has been offline a while.
void main() {
  test('offline shows only after the grace period', () {
    final g = LinkGrace(grace: const Duration(seconds: 30));
    final t0 = DateTime(2026, 9, 29, 4);
    expect(g.shown(noInternet, t0), isNull, reason: 'just booted');
    expect(g.untilShown(t0), const Duration(seconds: 30));
    expect(g.shown(noInternet, t0.add(const Duration(seconds: 29))), isNull);
    // Wi-Fi up, cloud not yet: the clock keeps running.
    expect(g.shown(cloudUnreachable, t0.add(const Duration(seconds: 31))),
        cloudUnreachable);
    expect(g.untilShown(t0.add(const Duration(seconds: 31))), isNull);
  });

  test('coming back online resets it', () {
    final g = LinkGrace(grace: const Duration(seconds: 30));
    final t0 = DateTime(2026, 9, 29, 4);
    g.shown(noInternet, t0);
    expect(g.shown(null, t0.add(const Duration(seconds: 40))), isNull);
    expect(g.untilShown(t0.add(const Duration(seconds: 40))), isNull);
    expect(g.shown(noInternet, t0.add(const Duration(seconds: 50))), isNull,
        reason: 'a new outage waits again');
  });
}
