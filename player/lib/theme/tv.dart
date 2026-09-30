import 'package:flutter/material.dart';

/// Motion and color for the TV canvas.
///
/// Durations stay short. flutter-pi has no Impeller, so motion is opacity,
/// translation, and scale.
abstract final class TvMotion {
  static const focus = Duration(milliseconds: 180);
  static const push = Duration(milliseconds: 320);
  static const slide = Duration(milliseconds: 400);
  static const curve = Curves.easeOutCubic;
  static const pushDx = 24.0;
}

abstract final class TvColors {
  static const canvasTop = Color(0xFFF7F7F8);
  static const canvasMid = Color(0xFFE9E7EC);
  static const canvasBottom = Color(0xFFF4F2F5);
  static const ink = Color(0xFF1C1C1E);
  static const muted = Color(0xFF8E8E93);
  static const faint = Color(0xFFAEAEB2);
  static const pill = Color(0xEBFFFFFF);
  static const pillSolid = Color(0xFFF7F7F8);
  static const secondaryFill = Color(0xFF8D8D92);
  static const shadow = Color(0x1F000000);
}
