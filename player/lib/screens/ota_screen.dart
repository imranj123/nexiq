import 'package:flutter/material.dart';

import '../models/ota_state.dart';
import '../widgets/tv_frame.dart';

/// Update screen. It only appears when [otaTakesOver] is true, and it does not
/// start or cancel an update — that command is a later change.
class OtaScreen extends StatelessWidget {
  const OtaScreen({super.key, required this.ota});

  final OtaStatus ota;

  @override
  Widget build(BuildContext context) {
    return TvStage(
      swapKey: 'ota-${ota.phase}',
      title: _title,
      subtitle: _subtitle,
      // From installing on, cutting the power is what could hurt.
      footnote: const {
        'verifying',
        'installing',
        'reboot_pending',
        'confirming'
      }.contains(ota.phase)
          ? 'Leave the power connected.'
          : null,
      // Always something moving: the progress when the box reports it, a
      // running bar when it doesn't, so a long step never looks hung.
      status: ota.phase == 'offered' ? null : _progress(),
    );
  }

  String get _title {
    switch (ota.phase) {
      case 'offered':
        return 'Update Available';
      case 'downloading':
        return 'Downloading Update';
      case 'verifying':
        return 'Checking Update';
      case 'installing':
        return 'Installing Update';
      case 'reboot_pending':
        return 'Restarting';
      case 'confirming':
        return 'Finishing Update';
      default:
        return 'Update';
    }
  }

  String get _subtitle {
    final version = ota.version.isEmpty ? '' : 'Version ${ota.version}. ';
    if (ota.error.isNotEmpty) return ota.error;
    switch (ota.phase) {
      case 'offered':
        return '${version}The update will install when this screen is idle.';
      case 'downloading':
        return '${version}Downloading the update.';
      case 'verifying':
        return '${version}Making sure the download is complete and genuine.';
      case 'installing':
        return '${version}Installing. This takes a few minutes.';
      case 'reboot_pending':
        return ota.version.isEmpty
            ? 'The update is installed. Restarting to start using it.'
            : 'Version ${ota.version} is installed. Restarting to start using it.';
      case 'confirming':
        final running = ota.version.isEmpty
            ? 'The new version is running.'
            : 'Version ${ota.version} is running.';
        return '$running Checking that everything works: about a minute. '
            'You don\'t need to do anything.';
      default:
        return version.trim();
    }
  }

  Widget _progress() {
    // Only downloading and installing report how far they are.
    final value =
        ota.showsProgress && ota.phase != 'verifying' ? ota.progress : null;
    return TvActivityBar(value: value);
  }
}
