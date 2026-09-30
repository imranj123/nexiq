import 'dart:math' as math;

import 'package:flutter/material.dart';
import 'package:flutter/scheduler.dart';

import '../services/splash_handoff.dart';

/// Layout of the NEXIQ boot screen on a 1920x1080 reference canvas.
///
/// The boot screen is one screen driven by three programs in turn — U-Boot,
/// then nexiq-splash on the framebuffer, then this widget — with the progress
/// bar moving forward across all of them (see make-boot-splash.sh). So these
/// numbers mirror the layout block in assets/brand/boot-splash/
/// make-boot-splash.sh; os/tests/boot-splash.sh fails if they drift. Y values
/// are element centres — for text, of the ink box.
abstract final class BootSplashLayout {
  static const double refHeight = 1080;

  static const double badgeHeight = 150;
  static const double badgeCenterY = 478;

  static const double barWidth = 344;
  static const double barHeight = 5;
  static const double barCenterY = 706;
  static const Color barTrack = Color(0xFF1E1E1F);
  static const Color barFill = Color(0xFFFFFFFF);

  /// Fill when Linux takes over from U-Boot (its last bar step). The player
  /// starts here only if nexiq-splash left no position ([readSplashHandoff]).
  static const double bootFill = 0.20;

  static const String labelText = 'NEXIQ OS';
  static const double labelSize = 14.5;
  static const double labelTracking = 0.8;
  static const double labelCenterY = 734;
  static const Color labelColor = Color(0xFF666666);

  static const String footerText = 'Powered by Difference Digital';
  static const double footerSize = 17.5;
  static const double footerCenterY = 1024;
  static const Color footerColor = Color(0xFFD4D4D4);
}

/// Where the centre of a line's ink sits, as a fraction of the font size below
/// the top of its line box (Inter, default line height). Measured against the
/// generated still, so text lands on the same pixels in both stages.
const double _labelInkCenter = 0.63;
const double _footerInkCenter = 0.69;

/// Where nexiq-splash left the progress bar when it handed the screen over
/// (0..1), or [BootSplashLayout.bootFill] if it did not run.
double readSplashHandoff({String path = '/run/nexiq-splash/progress'}) {
  final v = double.tryParse(readHandoffFile(path)?.trim() ?? '');
  // Not on the appliance, or no splash ran: use U-Boot's last step.
  if (v == null || v < 0 || v > 100) return BootSplashLayout.bootFill;
  return v / 100;
}

/// The NEXIQ boot screen: badge, progress bar, "NEXIQ OS", footer.
///
/// The bar starts at [startFill] — where nexiq-splash left it — and eases
/// towards 90% while the player waits for nexiqd. When [complete] turns true
/// it runs to 100% and then calls [onFinished].
///
/// There is deliberately no fade-in (the design mockup has one): the screen
/// replaces an identical one, and fading from black would flash.
class SplashWidget extends StatefulWidget {
  const SplashWidget({
    super.key,
    this.complete = false,
    this.onFinished,
    this.startFill = BootSplashLayout.bootFill,
  });

  final bool complete;
  final VoidCallback? onFinished;
  final double startFill;

  @override
  State<SplashWidget> createState() => _SplashWidgetState();
}

class _SplashWidgetState extends State<SplashWidget>
    with SingleTickerProviderStateMixin {
  /// Waiting: approach [_waitCeiling] with this time constant, so the bar keeps
  /// moving however long nexiqd takes but never claims to be done.
  static const _waitCeiling = 0.90;
  static const _waitTau = Duration(seconds: 6);
  static const _finishDuration = Duration(milliseconds: 450);
  static const _holdAtFull = Duration(milliseconds: 150);

  late final _progress = ValueNotifier<double>(widget.startFill);
  late final Ticker _ticker;
  Duration? _finishStart;
  double _finishFrom = 0;
  bool _finished = false;

  @override
  void initState() {
    super.initState();
    _ticker = createTicker(_tick)..start();
  }

  @override
  void didUpdateWidget(covariant SplashWidget oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (widget.complete && !oldWidget.complete) _finishStart = null;
  }

  void _tick(Duration elapsed) {
    if (!widget.complete) {
      final t = elapsed.inMicroseconds / _waitTau.inMicroseconds;
      final from = widget.startFill;
      // Never backwards: a hand-off already past the ceiling just holds.
      _progress.value = from >= _waitCeiling
          ? from
          : _waitCeiling - (_waitCeiling - from) * math.exp(-t);
      return;
    }
    if (_finishStart == null) {
      _finishStart = elapsed;
      _finishFrom = _progress.value;
    }
    final since = elapsed - _finishStart!;
    final x =
        (since.inMicroseconds / _finishDuration.inMicroseconds).clamp(0.0, 1.0);
    _progress.value =
        _finishFrom + (1 - _finishFrom) * Curves.easeOutCubic.transform(x);
    if (since >= _finishDuration + _holdAtFull && !_finished) {
      _finished = true;
      _ticker.stop();
      widget.onFinished?.call();
    }
  }

  @override
  void dispose() {
    _ticker.dispose();
    _progress.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    return ColoredBox(
      color: Colors.black,
      child: LayoutBuilder(
        builder: (context, constraints) {
          final s = constraints.maxHeight / BootSplashLayout.refHeight;
          final w = constraints.maxWidth;

          Widget centredText(
              String text, TextStyle style, double centerY, double inkCenter) {
            final size = style.fontSize! * s;
            return Positioned(
              left: 0,
              right: 0,
              top: centerY * s - inkCenter * size,
              child: Text(
                text,
                textAlign: TextAlign.center,
                style: style.copyWith(
                  fontSize: size,
                  letterSpacing: (style.letterSpacing ?? 0) * s,
                ),
              ),
            );
          }

          final badgeH = BootSplashLayout.badgeHeight * s;
          final barW = BootSplashLayout.barWidth * s;
          final barH = BootSplashLayout.barHeight * s;

          return Stack(
            children: [
              Positioned(
                left: 0,
                right: 0,
                top: BootSplashLayout.badgeCenterY * s - badgeH / 2,
                height: badgeH,
                child: Image.asset(
                  'assets/images/nexiq-badge.png',
                  height: badgeH,
                  fit: BoxFit.contain,
                  filterQuality: FilterQuality.medium,
                ),
              ),
              Positioned(
                left: (w - barW) / 2,
                top: BootSplashLayout.barCenterY * s - barH / 2,
                width: barW,
                height: barH,
                child: CustomPaint(
                  painter: _ProgressBarPainter(_progress, glowSigma: 7 * s),
                ),
              ),
              centredText(
                BootSplashLayout.labelText,
                const TextStyle(
                  fontFamily: 'Inter',
                  fontWeight: FontWeight.w500,
                  fontSize: BootSplashLayout.labelSize,
                  letterSpacing: BootSplashLayout.labelTracking,
                  color: BootSplashLayout.labelColor,
                ),
                BootSplashLayout.labelCenterY,
                _labelInkCenter,
              ),
              centredText(
                BootSplashLayout.footerText,
                const TextStyle(
                  fontFamily: 'Inter',
                  fontWeight: FontWeight.w500,
                  fontSize: BootSplashLayout.footerSize,
                  color: BootSplashLayout.footerColor,
                ),
                BootSplashLayout.footerCenterY,
                _footerInkCenter,
              ),
            ],
          );
        },
      ),
    );
  }
}

/// Rounded track, the fill's soft white glow (the mockup's
/// `box-shadow: 0 0 8px rgba(255,255,255,.25)`), then the fill. Everything is
/// clipped to the track, as the mockup's `overflow-hidden` does.
class _ProgressBarPainter extends CustomPainter {
  _ProgressBarPainter(this.progress, {required this.glowSigma})
      : super(repaint: progress);

  final ValueNotifier<double> progress;
  final double glowSigma;

  @override
  void paint(Canvas canvas, Size size) {
    final r = Radius.circular(size.height / 2);
    final fillW = size.width * progress.value.clamp(0.0, 1.0);
    final fill = RRect.fromLTRBR(0, 0, fillW, size.height, r);
    final track = RRect.fromLTRBR(0, 0, size.width, size.height, r);

    canvas.clipRRect(track);
    canvas.drawRRect(track, Paint()..color = BootSplashLayout.barTrack);
    canvas.drawRRect(
      fill,
      Paint()
        ..color = const Color(0x40FFFFFF)
        ..maskFilter = MaskFilter.blur(BlurStyle.normal, glowSigma),
    );
    canvas.drawRRect(fill, Paint()..color = BootSplashLayout.barFill);
  }

  @override
  bool shouldRepaint(_ProgressBarPainter old) => old.glowSigma != glowSigma;
}
