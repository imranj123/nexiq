import 'dart:async';
import 'dart:math' as math;

import 'package:flutter/material.dart';

/// Material 3 Expressive clock card. Fills the zone; colors follow time of day.
class ClockFace extends StatefulWidget {
  const ClockFace({super.key});

  @override
  State<ClockFace> createState() => _ClockFaceState();
}

class _ClockFaceState extends State<ClockFace> {
  Timer? _timer;
  DateTime _now = DateTime.now();

  @override
  void initState() {
    super.initState();
    _timer = Timer.periodic(const Duration(seconds: 1), (_) {
      if (mounted) setState(() => _now = DateTime.now());
    });
  }

  @override
  void dispose() {
    _timer?.cancel();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    return LayoutBuilder(
      builder: (context, box) {
        final w = box.maxWidth;
        final h = box.maxHeight;
        final m = math.min(w, h);
        final scheme = ColorScheme.fromSeed(
          seedColor: _seed(_now.hour),
          brightness: _bright(_now.hour),
        );
        final radius = (m * 0.22).clamp(20.0, 40.0);
        final pad = (m * 0.1).clamp(12.0, 28.0);
        final labelSize = (m * 0.12).clamp(13.0, 22.0);
        final timeSize = (h * 0.42).clamp(32.0, 96.0);
        final chipSize = (m * 0.09).clamp(11.0, 18.0);
        final analog = (m * 0.72).clamp(56.0, 140.0);
        final short = h < 110;
        final hour12 = _now.hour % 12 == 0 ? 12 : _now.hour % 12;
        final time = '$hour12:${_two(_now.minute)}';
        final mute = scheme.onPrimaryContainer.withValues(alpha: 0.72);
        return ClipRRect(
          borderRadius: BorderRadius.circular(radius),
          child: ColoredBox(
            color: scheme.primaryContainer,
            child: Stack(
              fit: StackFit.expand,
              children: [
                CustomPaint(
                  painter: _Blobs(a: scheme.primary, b: scheme.tertiary),
                ),
                if (!short)
                  Positioned(
                    right: pad * 0.35,
                    top: 0,
                    bottom: 0,
                    width: analog,
                    child: Center(
                      child: CustomPaint(
                        size: Size.square(analog),
                        painter: _Hands(
                          now: _now,
                          ring: scheme.primary.withValues(alpha: 0.35),
                          hour: scheme.onPrimaryContainer,
                          minute: scheme.primary,
                          second: scheme.tertiary,
                          cap: scheme.onPrimaryContainer,
                        ),
                      ),
                    ),
                  ),
                Padding(
                  padding: EdgeInsets.all(pad),
                  child: DefaultTextStyle(
                    style: TextStyle(
                      fontFamily: 'Inter',
                      color: scheme.onPrimaryContainer,
                      decoration: TextDecoration.none,
                    ),
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Text(
                          _weekday[_now.weekday - 1],
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: TextStyle(
                            fontSize: labelSize,
                            fontWeight: FontWeight.w500,
                          ),
                        ),
                        const Spacer(),
                        Text(
                          time,
                          style: TextStyle(
                            fontSize: timeSize,
                            height: 0.95,
                            fontWeight: FontWeight.w500,
                          ),
                        ),
                        SizedBox(height: labelSize * 0.2),
                        Text(
                          _now.hour < 12 ? 'AM' : 'PM',
                          style: TextStyle(fontSize: chipSize, color: mute),
                        ),
                        if (!short) ...[
                          SizedBox(height: pad * 0.45),
                          Container(
                            padding: EdgeInsets.symmetric(
                              horizontal: chipSize * 0.7,
                              vertical: chipSize * 0.28,
                            ),
                            decoration: ShapeDecoration(
                              color: scheme.secondaryContainer,
                              shape: const StadiumBorder(),
                            ),
                            child: Text(
                              '${_weekdayShort[_now.weekday - 1]}, ${_month[_now.month - 1]} ${_now.day}',
                              style: TextStyle(
                                fontSize: chipSize * 0.92,
                                fontWeight: FontWeight.w500,
                                color: scheme.onSecondaryContainer,
                              ),
                            ),
                          ),
                        ],
                      ],
                    ),
                  ),
                ),
              ],
            ),
          ),
        );
      },
    );
  }
}

class _Blobs extends CustomPainter {
  _Blobs({required this.a, required this.b});

  final Color a;
  final Color b;

  @override
  void paint(Canvas canvas, Size size) {
    canvas.drawCircle(
      Offset(size.width * 0.88, size.height * 0.16),
      size.shortestSide * 0.52,
      Paint()..color = a.withValues(alpha: 0.16),
    );
    canvas.drawCircle(
      Offset(size.width * 0.1, size.height * 0.94),
      size.shortestSide * 0.46,
      Paint()..color = b.withValues(alpha: 0.2),
    );
  }

  @override
  bool shouldRepaint(_Blobs old) => old.a != a || old.b != b;
}

class _Hands extends CustomPainter {
  _Hands({
    required this.now,
    required this.ring,
    required this.hour,
    required this.minute,
    required this.second,
    required this.cap,
  });

  final DateTime now;
  final Color ring;
  final Color hour;
  final Color minute;
  final Color second;
  final Color cap;

  @override
  void paint(Canvas canvas, Size size) {
    final c = Offset(size.width / 2, size.height / 2);
    final r = size.shortestSide / 2;
    canvas.drawCircle(
      c,
      r * 0.96,
      Paint()
        ..style = PaintingStyle.stroke
        ..strokeWidth = r * 0.06
        ..color = ring,
    );
    for (var i = 0; i < 12; i++) {
      final a = (i / 12) * math.pi * 2 - math.pi / 2;
      final inner = r * (i % 3 == 0 ? 0.78 : 0.84);
      canvas.drawLine(
        Offset(c.dx + math.cos(a) * inner, c.dy + math.sin(a) * inner),
        Offset(c.dx + math.cos(a) * r * 0.9, c.dy + math.sin(a) * r * 0.9),
        Paint()
          ..color = hour.withValues(alpha: i % 3 == 0 ? 0.9 : 0.4)
          ..strokeWidth = i % 3 == 0 ? r * 0.045 : r * 0.028
          ..strokeCap = StrokeCap.round,
      );
    }
    final hourA =
        ((now.hour % 12) + now.minute / 60) / 12 * math.pi * 2 - math.pi / 2;
    final minA =
        (now.minute + now.second / 60) / 60 * math.pi * 2 - math.pi / 2;
    final secA = now.second / 60 * math.pi * 2 - math.pi / 2;
    _hand(canvas, c, hourA, r * 0.48, r * 0.08, hour);
    _hand(canvas, c, minA, r * 0.7, r * 0.055, minute);
    _hand(canvas, c, secA, r * 0.78, r * 0.03, second);
    canvas.drawCircle(c, r * 0.08, Paint()..color = cap);
  }

  void _hand(
    Canvas canvas,
    Offset c,
    double a,
    double len,
    double width,
    Color color,
  ) {
    canvas.drawLine(
      c,
      Offset(c.dx + math.cos(a) * len, c.dy + math.sin(a) * len),
      Paint()
        ..color = color
        ..strokeWidth = width
        ..strokeCap = StrokeCap.round,
    );
  }

  @override
  bool shouldRepaint(_Hands old) => old.now != now;
}

String _two(int n) => n.toString().padLeft(2, '0');

Color _seed(int hour) {
  if (hour >= 5 && hour < 11) return const Color(0xFFE8A317);
  if (hour >= 11 && hour < 17) return const Color(0xFF3D8FD4);
  if (hour >= 17 && hour < 20) return const Color(0xFFE07A3D);
  return const Color(0xFF3D4A8F);
}

Brightness _bright(int hour) {
  if (hour >= 5 && hour < 17) return Brightness.light;
  return Brightness.dark;
}

const _weekday = [
  'Monday',
  'Tuesday',
  'Wednesday',
  'Thursday',
  'Friday',
  'Saturday',
  'Sunday',
];
const _weekdayShort = ['Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat', 'Sun'];
const _month = [
  'Jan',
  'Feb',
  'Mar',
  'Apr',
  'May',
  'Jun',
  'Jul',
  'Aug',
  'Sep',
  'Oct',
  'Nov',
  'Dec',
];
