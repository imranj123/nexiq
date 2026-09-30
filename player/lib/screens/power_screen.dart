import 'package:flutter/material.dart';

import '../widgets/tv_frame.dart';

/// Full-screen notice while the box restarts or turns off.
///
/// Shown only when nexiqd reports `power` as `reboot` or `shutdown`.
class PowerScreen extends StatelessWidget {
  const PowerScreen({super.key, required this.action});

  final String action;

  bool get _off => action == 'shutdown';

  @override
  Widget build(BuildContext context) {
    return TvStage(
      swapKey: 'power-$action',
      title: _off ? 'Shutting Down' : 'Restarting',
      subtitle: _off
          ? 'Saving everything and turning off.'
          : 'This takes about a minute. It comes back on its own.',
      footnote: _off
          ? 'Wait until the screen goes dark before unplugging.'
          : 'Leave the power connected.',
      mark: TvSideIcon(_off ? Icons.power_settings_new : Icons.restart_alt),
      // Something moves until the box goes, so it never reads as hung.
      status: const TvActivityBar(),
    );
  }
}
