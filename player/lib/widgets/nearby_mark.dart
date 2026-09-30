import 'dart:math' as math;

import 'package:flutter/material.dart';

import '../theme/tv.dart';
import 'nexiq_badge.dart';

/// "Bring your phone close", told the way Apple sets up a new accessory: the
/// Nexiq badge waits in a soft glow with ripples going out, a phone glides up
/// beside it, the badge answers with a bounce and a brighter ripple, and the
/// setup card rises on the phone's screen. Then the phone drifts away and
/// the loop starts again.
///
/// While a phone is actually [linked], it stays docked with its card up and
/// floats a little, and the ripples and the glow go on: the screen is still
/// working (joining Wi-Fi, then the fleet), and a still mark read as a hang.
///
/// Motion is transforms, opacity and gradients only: flutter-pi has no
/// Impeller, and one blurred shadow is the only costly paint.
class NearbyMark extends StatefulWidget {
  const NearbyMark({
    super.key,
    this.size = 440,
    this.animate = true,
    this.linked = false,
  });

  final double size;

  /// Off in tests and goldens, where an endless animation never settles.
  /// A still mark shows the phone docked with its card up.
  final bool animate;

  /// A phone is connected: it stays beside the badge.
  final bool linked;

  @override
  State<NearbyMark> createState() => _NearbyMarkState();
}

/// Where a still mark (or a linked one) rests in the loop: card up.
const _rest = 0.6;

class _NearbyMarkState extends State<NearbyMark>
    with SingleTickerProviderStateMixin {
  late final AnimationController _loop = AnimationController(
    vsync: this,
    duration: const Duration(milliseconds: 5200),
  );

  @override
  void initState() {
    super.initState();
    if (widget.animate) _loop.repeat();
  }

  @override
  void didUpdateWidget(NearbyMark old) {
    super.didUpdateWidget(old);
    if (widget.animate && !_loop.isAnimating) _loop.repeat();
    if (!widget.animate && _loop.isAnimating) _loop.stop();
  }

  @override
  void dispose() {
    _loop.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final s = widget.size;
    // Its own layer: the loop repaints only this, not the page around it
    // (gradient, text, the shadowed buttons). On a Pi 3 the whole page
    // repainting every frame held the scene at 30 fps.
    return RepaintBoundary(
      child: SizedBox.square(
        dimension: s,
        child: AnimatedBuilder(
          animation: _loop,
          builder: (context, _) {
            final t = widget.animate ? _loop.value : _rest;
            final beat = _Beat(t, linked: widget.linked || !widget.animate);
            final badge = s * 0.40;
            final badgeAt = Offset(-s * 0.09, -s * 0.05);
            return Stack(
              clipBehavior: Clip.none,
              alignment: Alignment.center,
              children: [
                Positioned.fill(
                  child: CustomPaint(
                    painter: _Ripples(
                      t: t,
                      burst: beat.burst,
                      center: badgeAt,
                      from: badge * 0.52,
                      to: s * 0.52,
                    ),
                  ),
                ),
                Transform.translate(
                  offset: badgeAt,
                  child: Transform.scale(
                    scale: 1 + 0.06 * beat.bounce + 0.012 * beat.breath,
                    // The badge (two colour filters, each an offscreen pass)
                    // is drawn once and cached; the bounce only scales it.
                    child: RepaintBoundary(
                      child: _Badge(size: badge, glow: _glowLevel(beat.breath)),
                    ),
                  ),
                ),
                Transform.translate(
                  offset: Offset.lerp(
                        Offset(s * 0.40, s * 0.30),
                        Offset(s * 0.24, s * 0.12),
                        beat.near,
                      )! +
                      Offset(0, s * 0.012 * beat.float),
                  child: Transform.rotate(
                    angle: _lerp(0.24, -0.08, beat.near),
                    child: Transform.scale(
                      scale: _lerp(0.9, 1, beat.near),
                      child: Opacity(
                        opacity: beat.near.clamp(0, 1),
                        // Cached like the badge: moving it (and its blurred
                        // shadow) is a transform, not a redraw. It repaints
                        // only while the card slides.
                        child: RepaintBoundary(
                          child: _Phone(width: s * 0.25, card: beat.card),
                        ),
                      ),
                    ),
                  ),
                ),
              ],
            );
          },
        ),
      ),
    );
  }
}

/// The halo's breath in a few steps, not a new value every frame: each new
/// value redraws the cached badge, a step only now and then.
double _glowLevel(double breath) => (breath * 4).round() / 4;

double _lerp(double a, double b, double t) => a + (b - a) * t;

/// 0 before [a], 1 after [b], linear between.
double _seg(double t, double a, double b) =>
    ((t - a) / (b - a)).clamp(0.0, 1.0).toDouble();

/// Where every part is at one moment of the loop.
class _Beat {
  _Beat(double t, {required bool linked}) {
    // Always: the glow breathes, twice a loop.
    breath = 0.5 + 0.5 * math.sin(t * math.pi * 4);
    if (linked) {
      near = 1;
      card = 1;
      bounce = 0;
      burst = null;
      // Once a loop, up and back: docked, but not frozen.
      float = math.sin(t * math.pi * 2);
      return;
    }
    float = 0;
    final arrive = Curves.easeOutCubic.transform(_seg(t, 0.02, 0.34));
    final leave = Curves.easeInCubic.transform(_seg(t, 0.78, 0.96));
    near = arrive * (1 - leave);
    bounce = math.sin(math.pi * _seg(t, 0.33, 0.46));
    final up = Curves.easeOutBack.transform(_seg(t, 0.38, 0.54));
    final down = Curves.easeInCubic.transform(_seg(t, 0.72, 0.82));
    card = up * (1 - down);
    burst = t >= 0.33 && t < 0.66 ? _seg(t, 0.33, 0.66) : null;
  }

  /// 0 far away, 1 docked beside the badge.
  late final double near;

  /// 0 hidden below the phone's screen, 1 risen.
  late final double card;

  /// The badge's answer as the phone arrives, 0–1–0.
  late final double bounce;

  late final double breath;

  /// A docked phone's drift, -1–1.
  late final double float;

  /// The bright ripple's progress, or null between them.
  late final double? burst;
}

/// The badge in ink, in a soft halo that breathes, with its N lit white.
class _Badge extends StatelessWidget {
  const _Badge({required this.size, required this.glow});

  final double size;
  final double glow;

  @override
  Widget build(BuildContext context) {
    return SizedBox.square(
      dimension: size * 1.9,
      child: Stack(
        alignment: Alignment.center,
        children: [
          // A soft ink halo: on the light canvas, depth reads where white
          // light wouldn't.
          DecoratedBox(
            decoration: BoxDecoration(
              shape: BoxShape.circle,
              gradient: RadialGradient(
                colors: [
                  TvColors.ink.withValues(alpha: 0.10 + 0.05 * glow),
                  TvColors.ink.withValues(alpha: 0.04 + 0.02 * glow),
                  TvColors.ink.withValues(alpha: 0),
                ],
                stops: const [0.3, 0.55, 1],
              ),
            ),
            child: SizedBox.square(dimension: size * 1.9),
          ),
          // White behind the N, which the badge cuts out.
          DecoratedBox(
            decoration: const BoxDecoration(
              color: Colors.white,
              shape: BoxShape.circle,
            ),
            child: SizedBox.square(dimension: size * 0.62),
          ),
          NexiqBadge(size: size, color: TvColors.ink),
        ],
      ),
    );
  }
}

/// Ripples leaving the badge, a third of a loop apart, and the brighter one
/// when the phone arrives.
class _Ripples extends CustomPainter {
  _Ripples({
    required this.t,
    required this.burst,
    required this.center,
    required this.from,
    required this.to,
  });

  final double t;
  final double? burst;
  final Offset center;
  final double from;
  final double to;

  @override
  void paint(Canvas canvas, Size size) {
    final c = size.center(Offset.zero) + center;
    for (var i = 0; i < 3; i++) {
      final p = (t * 2 + i / 3) % 1.0;
      final fade = math.pow(1 - p, 1.8).toDouble();
      canvas.drawCircle(
        c,
        from + (to - from) * Curves.easeOut.transform(p),
        Paint()
          ..style = PaintingStyle.stroke
          ..strokeWidth = 2
          ..color = TvColors.ink.withValues(alpha: 0.22 * fade),
      );
    }
    final b = burst;
    if (b != null) {
      final e = Curves.easeOutCubic.transform(b);
      canvas.drawCircle(
        c,
        from + (to - from) * 0.8 * e,
        Paint()
          ..style = PaintingStyle.stroke
          ..strokeWidth = 1 + 5 * (1 - b)
          ..color = TvColors.ink.withValues(alpha: 0.5 * (1 - b)),
      );
    }
  }

  @override
  bool shouldRepaint(_Ripples old) => old.t != t || old.burst != burst;
}

/// A phone with a dimmed wallpaper, and the setup card rising on it.
class _Phone extends StatelessWidget {
  const _Phone({required this.width, required this.card});

  final double width;
  final double card;

  @override
  Widget build(BuildContext context) {
    final w = width;
    final h = w * 2.05;
    final bezel = w * 0.035;
    final radius = w * 0.2;
    final screenW = w - bezel * 2;
    final screenH = h - bezel * 2;
    final cardH = screenH * 0.5;
    return Container(
      width: w,
      height: h,
      padding: EdgeInsets.all(bezel),
      decoration: BoxDecoration(
        color: TvColors.ink,
        borderRadius: BorderRadius.circular(radius),
        boxShadow: const [
          BoxShadow(
              color: Color(0x33000000), blurRadius: 28, offset: Offset(0, 14)),
        ],
      ),
      child: ClipRRect(
        borderRadius: BorderRadius.circular(radius - bezel),
        child: Stack(
          children: [
            // The home screen, dimmed behind the card.
            const Positioned.fill(
              child: DecoratedBox(
                decoration: BoxDecoration(
                  gradient: LinearGradient(
                    begin: Alignment.topLeft,
                    end: Alignment.bottomRight,
                    colors: [
                      Color(0xFF4A4E5A),
                      Color(0xFF2A2C33),
                      Color(0xFF3B3346)
                    ],
                  ),
                ),
              ),
            ),
            // The island.
            Positioned(
              top: screenH * 0.03,
              left: screenW * 0.34,
              right: screenW * 0.34,
              height: screenH * 0.045,
              child: DecoratedBox(
                decoration: BoxDecoration(
                  color: Colors.black,
                  borderRadius: BorderRadius.circular(screenH),
                ),
              ),
            ),
            // The card, from below the screen's edge.
            Positioned(
              left: screenW * 0.05,
              right: screenW * 0.05,
              height: cardH,
              bottom: _lerp(-cardH - screenW * 0.05, screenW * 0.05, card),
              child: _SetupCard(width: screenW * 0.9, height: cardH),
            ),
          ],
        ),
      ),
    );
  }
}

/// The phone's "NEXIQ screen nearby — Set Up" card, in miniature.
class _SetupCard extends StatelessWidget {
  const _SetupCard({required this.width, required this.height});

  final double width;
  final double height;

  @override
  Widget build(BuildContext context) {
    final u = width / 10;
    Widget bar(double f, double alpha) => Container(
          width: width * f,
          height: u * 0.42,
          decoration: BoxDecoration(
            color: TvColors.ink.withValues(alpha: alpha),
            borderRadius: BorderRadius.circular(u),
          ),
        );
    return DecoratedBox(
      decoration: BoxDecoration(
        color: const Color(0xFFF7F7F8),
        borderRadius: BorderRadius.circular(u * 1.6),
      ),
      child: Padding(
        padding: EdgeInsets.all(u * 0.8),
        child: Column(
          mainAxisAlignment: MainAxisAlignment.spaceBetween,
          children: [
            NexiqBadge(size: u * 3.4, color: TvColors.ink),
            bar(0.55, 0.85),
            bar(0.75, 0.25),
            Container(
              width: double.infinity,
              height: u * 1.5,
              decoration: BoxDecoration(
                color: TvColors.ink,
                borderRadius: BorderRadius.circular(u),
              ),
            ),
          ],
        ),
      ),
    );
  }
}
