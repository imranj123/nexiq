import 'dart:async';

import 'package:flutter/material.dart';

import '../models/player_state.dart';
import '../theme/tv.dart';

/// The pairing code (XXXX-XXXX) and how long it lasts. The daemon asks the
/// cloud for a new code when this one runs out.
class PairingPanel extends StatefulWidget {
  const PairingPanel({super.key, required this.pairing, this.now});

  final Pairing? pairing;

  /// The clock, for tests.
  final DateTime Function()? now;

  @override
  State<PairingPanel> createState() => _PairingPanelState();
}

class _PairingPanelState extends State<PairingPanel> {
  Timer? _tick;

  @override
  void initState() {
    super.initState();
    if (widget.now == null) {
      _tick = Timer.periodic(const Duration(seconds: 1), (_) {
        if (mounted) setState(() {});
      });
    }
  }

  @override
  void dispose() {
    _tick?.cancel();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final pairing = widget.pairing;
    final now = (widget.now ?? DateTime.now)();
    final left = pairing?.expiresAt.difference(now) ?? Duration.zero;
    final live = pairing != null && left > Duration.zero;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      mainAxisSize: MainAxisSize.min,
      children: [
        Text(
          live ? pairing.code : '····-····',
          style: const TextStyle(
            fontSize: 64,
            fontWeight: FontWeight.w500,
            letterSpacing: 8,
            fontFeatures: [FontFeature.tabularFigures()],
            color: TvColors.ink,
          ),
        ),
        const SizedBox(height: 8),
        Text(
          live ? 'Expires in ${countdown(left)}' : 'Getting a new code…',
          style: const TextStyle(fontSize: 16, color: TvColors.muted),
        ),
      ],
    );
  }
}

/// m:ss for a countdown.
String countdown(Duration left) {
  final s = left.inSeconds.clamp(0, 99 * 60);
  return '${s ~/ 60}:${(s % 60).toString().padLeft(2, '0')}';
}

/// Why a phone's claim did not go through, for the TV.
String claimRejectedMessage(String reason) {
  switch (reason) {
    case 'expired':
      return 'That setup expired. Add this display again from the NEXIQ app.';
    case 'used':
      return 'That setup was already used. Add this display again from the NEXIQ app.';
    case 'wrong_org':
      return 'This display belongs to another organization.';
    case 'plan_limit':
      return 'Your NEXIQ plan has no room for another display. Upgrade it, then add this display again.';
    default:
      return 'The NEXIQ app could not add this display. Try again, or use the code.';
  }
}
