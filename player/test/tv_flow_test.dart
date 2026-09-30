import 'package:flutter_test/flutter_test.dart';
import 'package:nexiq_player/models/link_status.dart';
import 'package:nexiq_player/models/ota_state.dart';
import 'package:nexiq_player/models/player_state.dart';
import 'package:nexiq_player/setup/setup_flow.dart';

void main() {
  test('device setup skips region and language', () {
    expect(setupSteps(SetupPath.unset), [SetupStep.chooser]);
    expect(setupSteps(SetupPath.device), [
      SetupStep.chooser,
      SetupStep.pair,
      SetupStep.wifi,
      SetupStep.update,
      SetupStep.name,
      SetupStep.signIn,
      SetupStep.welcome,
    ]);
    expect(setupSteps(SetupPath.manual).take(5), [
      SetupStep.chooser,
      SetupStep.region,
      SetupStep.language,
      SetupStep.pair,
      SetupStep.wifi,
    ]);
  });

  test('update step is skipped unless a version is offered', () {
    final steps = setupSteps(SetupPath.device);
    final wifi = steps.indexOf(SetupStep.wifi);
    final name = steps.indexOf(SetupStep.name);
    expect(stepIndex(steps, wifi, 1, offer: false), name);
    expect(stepIndex(steps, wifi, 1, offer: true),
        steps.indexOf(SetupStep.update));
    expect(stepIndex(steps, name, -1, offer: false), wifi);
  });

  test('update screen stays off unless the box reports one', () {
    expect(otaTakesOver(null, screenBusy: false), isFalse);
    expect(
      otaTakesOver(const OtaStatus(phase: 'idle'), screenBusy: false),
      isFalse,
    );
    expect(
      otaTakesOver(const OtaStatus(phase: 'offered'), screenBusy: true),
      isFalse,
    );
    expect(
      otaTakesOver(const OtaStatus(phase: 'downloading'), screenBusy: true),
      isFalse,
    );
    expect(
      otaTakesOver(const OtaStatus(phase: 'offered'), screenBusy: false),
      isTrue,
    );
    // Mandatory or not, content keeps playing until the install.
    expect(
      otaTakesOver(
        const OtaStatus(phase: 'offered', mandatory: true),
        screenBusy: true,
      ),
      isFalse,
    );
    expect(
      otaTakesOver(
        const OtaStatus(phase: 'deferred', mandatory: true),
        screenBusy: false,
      ),
      isFalse,
    );
    expect(
      otaTakesOver(const OtaStatus(phase: 'installing'), screenBusy: true),
      isTrue,
    );
    for (final done in ['succeeded', 'failed', 'rolled_back', 'cancelled']) {
      expect(
        otaTakesOver(OtaStatus(phase: done), screenBusy: false),
        isFalse,
      );
    }
    expect(
      otaTakesOver(const OtaStatus(phase: 'reboot_pending'), screenBusy: true),
      isTrue,
    );
    expect(
      otaTakesOver(const OtaStatus(phase: 'confirming'), screenBusy: true),
      isTrue,
    );
  });

  test('link message names the nearest failure', () {
    expect(
      linkMessage(daemonDown: true, wifi: true, cloud: true),
      boxUnreachable,
    );
    expect(
      linkMessage(daemonDown: false, wifi: false, cloud: false),
      noInternet,
    );
    expect(
      linkMessage(daemonDown: false, wifi: true, cloud: false),
      cloudUnreachable,
    );
    expect(linkMessage(daemonDown: false, wifi: true, cloud: true), isNull);
  });

  test('player state ignores a missing update object', () {
    final state = PlayerState.fromJson(const {
      'device_id': 'box',
      'setup_complete': false,
    });
    expect(state.ota, isNull);
    expect(state.deviceId, 'box');
    expect(state.power, isEmpty);
  });

  test('player state reads an update object', () {
    final state = PlayerState.fromJson(const {
      'ota': {
        'phase': 'Downloading',
        'version': '1.4.0',
        'progress': 0.4,
        'mandatory': false,
      },
    });
    expect(state.ota?.phase, 'downloading');
    expect(state.ota?.version, '1.4.0');
    expect(state.ota?.progress, 0.4);
    expect(state.ota?.changelog, isEmpty);
  });

  test('player state reads a changelog', () {
    final state = PlayerState.fromJson(const {
      'ota': {
        'phase': 'offered',
        'version': '1.4.0',
        'changelog': ['Faster boot', 'Wi-Fi fix'],
      },
    });
    expect(state.ota?.changelog, ['Faster boot', 'Wi-Fi fix']);
  });

  test('player state reads a low supply, and ignores a missing one', () {
    expect(PlayerState.fromJson(const {}).powerLow, isFalse);
    expect(
      PlayerState.fromJson(const {'power_low': true}).powerLow,
      isTrue,
    );
  });

  test('player state reads a restart or shutdown', () {
    expect(
      PlayerState.fromJson(const {'power': 'Reboot'}).power,
      'reboot',
    );
    expect(
      PlayerState.fromJson(const {'power': 'shutdown'}).power,
      'shutdown',
    );
  });
}
