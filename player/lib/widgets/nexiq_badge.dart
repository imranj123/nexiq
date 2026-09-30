import 'package:flutter/material.dart';

import 'nexiq_mark_paths.dart';

/// The Nexiq badge (the nine-lobed cookie with the mark's planes cut out), in
/// one colour. Whatever sits behind shows through the planes.
///
/// Drawn as vector paths, so it's sharp at any size and under any transform.
/// (It was a tinted PNG: two colour filters, each an offscreen pass, and a
/// bitmap that went jagged when the scene scaled its cached layer on a Pi 3.)
class NexiqBadge extends StatelessWidget {
  const NexiqBadge({super.key, required this.size, required this.color});

  final double size;
  final Color color;

  @override
  Widget build(BuildContext context) {
    return CustomPaint(
      size: Size.square(size),
      painter: _BadgePainter(color),
    );
  }
}

/// The badge's outline on its 100 x 100 canvas: the cookie less the rear fin
/// (itself less the seam) and the front plane. Built once.
final Path badgePath = () {
  final rear = Path.combine(PathOperation.difference, parseBadgePath(badgeRear),
      parseBadgePath(badgeSeam));
  final planes =
      Path.combine(PathOperation.union, rear, parseBadgePath(badgeFront));
  return Path.combine(
      PathOperation.difference, parseBadgePath(badgeCookie), planes);
}();

class _BadgePainter extends CustomPainter {
  _BadgePainter(this.color);

  final Color color;

  @override
  void paint(Canvas canvas, Size size) {
    canvas.save();
    canvas.scale(size.width / 100, size.height / 100);
    canvas.drawPath(badgePath, Paint()..color = color);
    canvas.restore();
  }

  @override
  bool shouldRepaint(_BadgePainter old) => old.color != color;
}

/// Parses the absolute M, L, C and Z commands the badge's paths are made of.
Path parseBadgePath(String d) {
  final tokens =
      RegExp(r'[MLCZ]|-?\d*\.?\d+').allMatches(d).map((m) => m[0]!).toList();
  final path = Path();
  var i = 0;
  double next() => double.parse(tokens[i++]);
  while (i < tokens.length) {
    switch (tokens[i++]) {
      case 'M':
        path.moveTo(next(), next());
      case 'L':
        path.lineTo(next(), next());
      case 'C':
        path.cubicTo(next(), next(), next(), next(), next(), next());
      case 'Z':
        path.close();
      default:
        throw FormatException('unexpected path command', d, i - 1);
    }
  }
  return path;
}
