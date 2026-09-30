import 'package:flutter/material.dart';

import '../models/player_state.dart';
import '../theme/tv.dart';
import '../widgets/pairing_panel.dart';
import '../widgets/qr_mark.dart';
import '../widgets/tv_frame.dart';

/// Shown when setup is finished and nothing plays: the pairing code while
/// the screen belongs to no one, else how to give it something to show.
class EmptyContentScreen extends StatelessWidget {
  const EmptyContentScreen({
    super.key,
    required this.state,
    this.onSettings,
    this.now,
  });

  final PlayerState state;
  final VoidCallback? onSettings;

  /// The clock, for tests.
  final DateTime Function()? now;

  String get deviceId => state.deviceId;

  @override
  Widget build(BuildContext context) {
    final pairing = state.pairing;
    return Material(
      type: MaterialType.transparency,
      child: Stack(
        fit: StackFit.expand,
        children: [
          if (!state.claimed)
            TvStage(
              swapKey: 'pairing',
              title: 'Add This Display',
              subtitle: state.claimRejected.isNotEmpty
                  ? claimRejectedMessage(state.claimRejected)
                  : 'Scan the code with your phone, or enter it in NEXIQ under Displays, Add display.',
              onSettings: onSettings,
              mark: pairing == null || pairing.claimUrl.isEmpty
                  ? null
                  : QrMark(data: pairing.claimUrl),
              status: PairingPanel(pairing: pairing, now: now),
            )
          else
            TvStage(
              swapKey: 'empty',
              title: 'No Content to\nDisplay',
              titleSize: 56,
              titleHeight: 1.05,
              subtitle: state.org.isEmpty
                  ? 'Assign a playlist and this screen updates on its own.'
                  : 'In ${state.org}. Assign a playlist and this screen updates on its own.',
              onSettings: onSettings,
              status: const Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  _Step(
                    icon: Icons.smartphone_outlined,
                    label: 'Phone',
                    body: 'Open this display, then choose a playlist.',
                  ),
                  SizedBox(height: 22),
                  _Step(
                    icon: Icons.cloud_outlined,
                    label: 'Admin',
                    body: 'Publish a playlist, then assign it to this display.',
                  ),
                ],
              ),
            ),
          if (deviceId.isNotEmpty)
            Positioned(
              top: 28,
              right: 40,
              child: Text(
                '•  Device ID: $deviceId',
                style: const TextStyle(
                  fontSize: 13,
                  color: TvColors.muted,
                  decoration: TextDecoration.none,
                ),
              ),
            ),
          const Positioned(
            left: 72,
            bottom: 28,
            child: Text(
              'Standby Mode  •  Listening for playlist assignments...',
              style: TextStyle(
                fontSize: 13,
                color: TvColors.faint,
                decoration: TextDecoration.none,
              ),
            ),
          ),
        ],
      ),
    );
  }
}

class _Step extends StatelessWidget {
  const _Step({required this.icon, required this.label, required this.body});

  final IconData icon;
  final String label;
  final String body;

  @override
  Widget build(BuildContext context) {
    return Row(
      crossAxisAlignment: CrossAxisAlignment.center,
      children: [
        Icon(icon, size: 26, color: TvColors.ink),
        const SizedBox(width: 14),
        Flexible(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(
                label,
                style: const TextStyle(
                  fontSize: 18,
                  height: 1.2,
                  fontWeight: FontWeight.w500,
                  color: TvColors.ink,
                ),
              ),
              const SizedBox(height: 2),
              Text(
                body,
                style: const TextStyle(
                  fontSize: 15,
                  height: 1.3,
                  color: TvColors.muted,
                ),
              ),
            ],
          ),
        ),
      ],
    );
  }
}
