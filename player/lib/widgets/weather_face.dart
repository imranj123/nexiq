import 'dart:async';
import 'dart:convert';
import 'dart:math' as math;

import 'package:flutter/material.dart';
import 'package:http/http.dart' as http;

/// Material 3 Expressive weather card. Fills the zone; colors follow conditions.
class WeatherFace extends StatefulWidget {
  const WeatherFace({super.key, required this.place});

  final String place;

  @override
  State<WeatherFace> createState() => _WeatherFaceState();
}

class _Wx {
  const _Wx({
    required this.city,
    required this.temp,
    required this.high,
    required this.low,
    required this.code,
    required this.day,
  });

  final String city;
  final int temp;
  final int high;
  final int low;
  final int code;
  final bool day;
}

class _WeatherFaceState extends State<WeatherFace>
    with SingleTickerProviderStateMixin {
  _Wx? _wx;
  String? _error;
  Timer? _poll;
  late final AnimationController _pulse;

  @override
  void initState() {
    super.initState();
    _pulse = AnimationController(
      vsync: this,
      duration: const Duration(seconds: 8),
    )..repeat();
    _load();
    _poll = Timer.periodic(const Duration(minutes: 10), (_) => _load());
  }

  @override
  void didUpdateWidget(WeatherFace oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (oldWidget.place != widget.place) _load();
  }

  @override
  void dispose() {
    _poll?.cancel();
    _pulse.dispose();
    super.dispose();
  }

  Future<void> _load() async {
    final query = widget.place.trim();
    if (query.isEmpty) {
      if (mounted) {
        setState(() => _error = 'Set a city on this weather widget.');
      }
      return;
    }
    try {
      final geoRes = await http
          .get(Uri.https('geocoding-api.open-meteo.com', '/v1/search', {
            'name': query,
            'count': '1',
          }))
          .timeout(const Duration(seconds: 8));
      final geo = jsonDecode(geoRes.body) as Map<String, dynamic>;
      final hits = geo['results'] as List<dynamic>? ?? const [];
      if (hits.isEmpty) {
        if (mounted) setState(() => _error = 'No weather for “$query”.');
        return;
      }
      final hit = hits.first as Map<String, dynamic>;
      final wxRes = await http
          .get(Uri.https('api.open-meteo.com', '/v1/forecast', {
            'latitude': '${hit['latitude']}',
            'longitude': '${hit['longitude']}',
            'current': 'temperature_2m,weather_code,is_day',
            'daily': 'temperature_2m_max,temperature_2m_min',
            'forecast_days': '1',
            'timezone': 'auto',
          }))
          .timeout(const Duration(seconds: 8));
      final body = jsonDecode(wxRes.body) as Map<String, dynamic>;
      final current = body['current'] as Map<String, dynamic>? ?? const {};
      final daily = body['daily'] as Map<String, dynamic>? ?? const {};
      final highs = daily['temperature_2m_max'] as List<dynamic>? ?? const [];
      final lows = daily['temperature_2m_min'] as List<dynamic>? ?? const [];
      final wx = _Wx(
        city: '${hit['name'] ?? query}',
        temp: (current['temperature_2m'] as num?)?.round() ?? 0,
        high: highs.isNotEmpty ? (highs.first as num).round() : 0,
        low: lows.isNotEmpty ? (lows.first as num).round() : 0,
        code: (current['weather_code'] as num?)?.round() ?? 0,
        day: (current['is_day'] as num?)?.toInt() != 0,
      );
      if (mounted) {
        setState(() {
          _wx = wx;
          _error = null;
        });
      }
    } catch (_) {
      if (mounted) setState(() => _error = 'Can’t reach weather.');
    }
  }

  @override
  Widget build(BuildContext context) {
    return LayoutBuilder(
      builder: (context, box) {
        final w = box.maxWidth;
        final h = box.maxHeight;
        final m = math.min(w, h);
        final code = _wx?.code ?? 2;
        final day = _wx?.day ?? true;
        final scheme = ColorScheme.fromSeed(
          seedColor: _seed(code, day),
          brightness: _bright(code, day),
        );
        final radius = (m * 0.22).clamp(20.0, 40.0);
        final pad = (m * 0.1).clamp(12.0, 28.0);
        final citySize = (m * 0.12).clamp(13.0, 22.0);
        final tempSize = (h * 0.42).clamp(32.0, 96.0);
        final condSize = (m * 0.09).clamp(11.0, 18.0);
        final glyph = (m * 0.62).clamp(48.0, 128.0);
        final short = h < 110;
        return ClipRRect(
          borderRadius: BorderRadius.circular(radius),
          child: ColoredBox(
            color: scheme.primaryContainer,
            child: Stack(
              fit: StackFit.expand,
              children: [
                AnimatedBuilder(
                  animation: _pulse,
                  builder: (_, __) {
                    final s = 1 + math.sin(_pulse.value * math.pi * 2) * 0.04;
                    return Stack(
                      fit: StackFit.expand,
                      children: [
                        CustomPaint(
                          painter: _Blobs(
                            a: scheme.primary,
                            b: scheme.tertiary,
                            t: _pulse.value,
                          ),
                        ),
                        if (!short)
                          Positioned(
                            right: -glyph * 0.12,
                            top: pad * 0.4,
                            child: Transform.scale(
                              scale: s,
                              child: Icon(
                                _icon(code, day),
                                size: glyph,
                                color: scheme.primary.withValues(alpha: 0.88),
                              ),
                            ),
                          ),
                      ],
                    );
                  },
                ),
                Padding(
                  padding: EdgeInsets.all(pad),
                  child: DefaultTextStyle(
                    style: TextStyle(
                      fontFamily: 'Inter',
                      color: scheme.onPrimaryContainer,
                      decoration: TextDecoration.none,
                    ),
                    child: _body(
                      scheme: scheme,
                      citySize: citySize,
                      tempSize: tempSize,
                      condSize: condSize,
                      short: short,
                      pad: pad,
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

  Widget _body({
    required ColorScheme scheme,
    required double citySize,
    required double tempSize,
    required double condSize,
    required bool short,
    required double pad,
  }) {
    final mute = scheme.onPrimaryContainer.withValues(alpha: 0.72);
    if (_error != null) {
      return Align(
        alignment: Alignment.bottomLeft,
        child: Text(_error!, style: TextStyle(fontSize: condSize, color: mute)),
      );
    }
    if (_wx == null) {
      return Align(
        alignment: Alignment.bottomLeft,
        child: Text('Updating…',
            style: TextStyle(fontSize: condSize, color: mute)),
      );
    }
    final wx = _wx!;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Text(
          wx.city,
          maxLines: 1,
          overflow: TextOverflow.ellipsis,
          style: TextStyle(fontSize: citySize, fontWeight: FontWeight.w500),
        ),
        const Spacer(),
        Text(
          '${wx.temp}°',
          style: TextStyle(
            fontSize: tempSize,
            height: 0.95,
            fontWeight: FontWeight.w500,
          ),
        ),
        SizedBox(height: citySize * 0.2),
        Text(
          _condition(wx.code, wx.day),
          maxLines: 1,
          overflow: TextOverflow.ellipsis,
          style: TextStyle(fontSize: condSize, color: mute),
        ),
        if (!short) ...[
          SizedBox(height: pad * 0.45),
          Container(
            padding: EdgeInsets.symmetric(
              horizontal: condSize * 0.7,
              vertical: condSize * 0.28,
            ),
            decoration: ShapeDecoration(
              color: scheme.secondaryContainer,
              shape: const StadiumBorder(),
            ),
            child: Text(
              'H:${wx.high}°  L:${wx.low}°',
              style: TextStyle(
                fontSize: condSize * 0.92,
                fontWeight: FontWeight.w500,
                color: scheme.onSecondaryContainer,
              ),
            ),
          ),
        ],
      ],
    );
  }
}

class _Blobs extends CustomPainter {
  _Blobs({required this.a, required this.b, required this.t});

  final Color a;
  final Color b;
  final double t;

  @override
  void paint(Canvas canvas, Size size) {
    final drift = math.sin(t * math.pi * 2);
    canvas.drawCircle(
      Offset(size.width * (0.86 + drift * 0.03), size.height * 0.18),
      size.shortestSide * 0.55,
      Paint()..color = a.withValues(alpha: 0.18),
    );
    canvas.drawCircle(
      Offset(size.width * (0.12 - drift * 0.04), size.height * 0.92),
      size.shortestSide * 0.48,
      Paint()..color = b.withValues(alpha: 0.22),
    );
  }

  @override
  bool shouldRepaint(_Blobs old) => old.t != t || old.a != a || old.b != b;
}

Color _seed(int code, bool day) {
  if (!day) return const Color(0xFF3D4A8F);
  if (code >= 95) return const Color(0xFF5B4B9A);
  if (code >= 71) return const Color(0xFF6B8CA8);
  if (code >= 51) return const Color(0xFF1565C0);
  if (code == 45 || code == 48) return const Color(0xFF7A8894);
  if (code >= 3) return const Color(0xFF5A7A90);
  if (code == 2) return const Color(0xFF3D8FD4);
  return const Color(0xFFE8A317);
}

Brightness _bright(int code, bool day) {
  if (!day || code >= 51) return Brightness.dark;
  return Brightness.light;
}

IconData _icon(int code, bool day) {
  if (code >= 95) return Icons.flash_on_rounded;
  if (code >= 71) return Icons.ac_unit_rounded;
  if (code >= 51) return Icons.water_drop_rounded;
  if (code == 45 || code == 48) return Icons.blur_on;
  if (code >= 3) return Icons.cloud_rounded;
  if (code == 2) return Icons.wb_cloudy_rounded;
  return day ? Icons.wb_sunny_rounded : Icons.nights_stay_rounded;
}

String _condition(int code, bool day) {
  if (code == 0) return day ? 'Sunny' : 'Clear';
  if (code == 1) return 'Mostly clear';
  if (code == 2) return 'Partly cloudy';
  if (code == 3) return 'Overcast';
  if (code == 45 || code == 48) return 'Foggy';
  if (code >= 51 && code <= 67) return 'Rain';
  if (code >= 71 && code <= 77) return 'Snow';
  if (code >= 80 && code <= 82) return 'Showers';
  if (code >= 85 && code <= 86) return 'Snow showers';
  if (code >= 95) return 'Thunderstorm';
  return 'Cloudy';
}
