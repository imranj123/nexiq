import 'package:flutter/material.dart';

import '../theme/tv.dart';

/// Wi-Fi, language, and a link error. Setup only — playback stays clear.
class SetupStatus extends StatelessWidget {
  const SetupStatus({
    super.key,
    required this.wifi,
    required this.language,
    this.error,
  });

  final bool wifi;
  final String language;
  final String? error;

  @override
  Widget build(BuildContext context) {
    // MaterialApp's fallback style is a yellow underline until text is in a Material.
    return Material(
      type: MaterialType.transparency,
      child: IgnorePointer(
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.end,
          children: [
            Row(
              mainAxisSize: MainAxisSize.min,
              children: [
                Icon(
                  wifi ? Icons.wifi : Icons.wifi_off,
                  size: 26,
                  color: TvColors.muted,
                ),
                if (language.isNotEmpty) ...[
                  const SizedBox(width: 12),
                  Text(
                    language,
                    style: const TextStyle(
                      fontSize: 18,
                      fontWeight: FontWeight.w500,
                      color: TvColors.muted,
                    ),
                  ),
                ],
              ],
            ),
            if (error != null) ...[
              const SizedBox(height: 8),
              Text(
                error!,
                textAlign: TextAlign.right,
                style: const TextStyle(fontSize: 16, color: TvColors.ink),
              ),
            ],
          ],
        ),
      ),
    );
  }
}
