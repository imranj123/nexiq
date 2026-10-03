import 'dart:async';

import 'package:flutter/material.dart';

import '../models/player_state.dart';
import '../theme/tv.dart';

/// Shown over everything while the cloud asks the screen to identify
/// itself: its name, large, so someone in the room can find it.
class IdentifyBanner extends StatefulWidget {
  const IdentifyBanner({super.key, required this.state});

  final PlayerState state;

  @override
  State<IdentifyBanner> createState() => _IdentifyBannerState();
}

class _IdentifyBannerState extends State<IdentifyBanner> {
  Timer? _end;
  Timer? _tick;

  @override
  void initState() {
    super.initState();
    _schedule();
  }

  @override
  void didUpdateWidget(IdentifyBanner old) {
    super.didUpdateWidget(old);
    _schedule();
  }

  /// Rebuild when identify ends, even if no other event arrives.
  void _schedule() {
    _end?.cancel();
    _tick?.cancel();
    _tick = null;
    final until = widget.state.identifyUntil;
    if (until == null) return;
    final left = until.difference(DateTime.now());
    if (left.isNegative) return;
    _tick = Timer.periodic(const Duration(seconds: 1), (_) {
      if (!mounted) return;
      if (!widget.state.identifying(DateTime.now())) {
        setState(() {});
        _tick?.cancel();
        _tick = null;
      }
    });
    _end = Timer(left, () {
      if (mounted) setState(() {});
    });
  }

  @override
  void dispose() {
    _end?.cancel();
    _tick?.cancel();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    if (!widget.state.identifying(DateTime.now())) {
      return const SizedBox.shrink();
    }
    final name =
        widget.state.name.isEmpty ? 'NEXIQ Display' : widget.state.name;
    return IgnorePointer(
      child: ColoredBox(
        color: const Color(0xE6000000),
        child: Center(
          child: Column(
            mainAxisSize: MainAxisSize.min,
            children: [
              const Icon(Icons.tv, size: 96, color: Colors.white),
              const SizedBox(height: 24),
              Text(
                name,
                textAlign: TextAlign.center,
                style: const TextStyle(
                  fontSize: 72,
                  fontWeight: FontWeight.w500,
                  color: Colors.white,
                  decoration: TextDecoration.none,
                ),
              ),
              const SizedBox(height: 12),
              Text(
                widget.state.deviceId,
                style: const TextStyle(
                  fontSize: 20,
                  letterSpacing: 2,
                  color: TvColors.faint,
                  decoration: TextDecoration.none,
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }
}
