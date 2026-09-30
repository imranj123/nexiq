import 'package:flutter/material.dart';

import '../models/playlist.dart';
import 'layout_slide.dart';
import 'slide_image.dart';

/// Renders a single playlist item — layout zones, text, or an image.
class PlaylistSlide extends StatelessWidget {
  const PlaylistSlide({super.key, required this.item});

  final PlaylistItem item;

  @override
  Widget build(BuildContext context) {
    final zones = item.layout?['zones'];
    if (zones is List && zones.isNotEmpty) {
      return LayoutSlide(layout: item.layout!);
    }
    final title = item.title ?? '';
    final subtitle = item.subtitle ?? '';
    final image = slideImage(item, width: screenPixelWidth(context));

    return ColoredBox(
      color: Colors.black,
      child: Stack(
        fit: StackFit.expand,
        children: [
          if (image != null)
            Image(
              image: image,
              fit: BoxFit.cover,
              gaplessPlayback: true,
              errorBuilder: (_, __, ___) => const SizedBox.shrink(),
            ),
          if (title.isNotEmpty || subtitle.isNotEmpty)
            DecoratedBox(
              decoration: BoxDecoration(
                gradient: LinearGradient(
                  begin: Alignment.bottomCenter,
                  end: Alignment.topCenter,
                  colors: [
                    Colors.black.withValues(alpha: 0.75),
                    Colors.transparent,
                  ],
                ),
              ),
              child: Align(
                alignment: Alignment.bottomLeft,
                child: Padding(
                  padding: const EdgeInsets.all(64),
                  child: Column(
                    mainAxisSize: MainAxisSize.min,
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      if (title.isNotEmpty)
                        Text(
                          title,
                          style: const TextStyle(
                            color: Colors.white,
                            fontSize: 56,
                            fontWeight: FontWeight.w500,
                          ),
                        ),
                      if (subtitle.isNotEmpty) ...[
                        const SizedBox(height: 12),
                        Text(
                          subtitle,
                          style: TextStyle(
                            color: Colors.white.withValues(alpha: 0.85),
                            fontSize: 28,
                          ),
                        ),
                      ],
                    ],
                  ),
                ),
              ),
            ),
          if (image == null && title.isEmpty && subtitle.isEmpty)
            const Center(
              child: Text(
                'NEXIQ',
                style: TextStyle(
                  color: Colors.white24,
                  fontSize: 48,
                  letterSpacing: 8,
                ),
              ),
            ),
        ],
      ),
    );
  }
}
