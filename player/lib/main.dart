import 'dart:async';

import 'package:flutter/foundation.dart';
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutterpi_gstreamer_video_player/flutterpi_gstreamer_video_player.dart';

import 'models/ota_state.dart';
import 'models/player_state.dart';
import 'screens/ota_screen.dart';
import 'screens/player_screen.dart';
import 'screens/power_screen.dart';
import 'screens/setup_screen.dart';
import 'screens/splash_screen.dart';
import 'services/daemon.dart';
import 'services/frame_stats.dart';
import 'services/splash_handoff.dart';
import 'widgets/identify_banner.dart';
import 'widgets/splash_widget.dart';
import 'widgets/tv_frame.dart';

/// Web preview only (`?power=reboot` or `?power=shutdown`).
String? _webPowerPreview() {
  if (!kIsWeb) return null;
  switch (Uri.base.queryParameters['power']?.trim().toLowerCase()) {
    case 'reboot':
    case 'restart':
      return 'reboot';
    case 'shutdown':
    case 'off':
      return 'shutdown';
    default:
      return null;
  }
}

/// Web preview only (`?ota=downloading`). flutter-pi sets [kIsWeb] false, so
/// the OS image never takes this path and shows an update only from nexiqd.
OtaStatus? _webOtaPreview() {
  if (!kIsWeb) return null;
  switch (Uri.base.queryParameters['ota']?.trim().toLowerCase()) {
    case 'offered':
      return const OtaStatus(
        phase: 'offered',
        version: '1.4.0',
        changelog: [
          'Faster cold boot',
          'Wi-Fi reconnects after a power loss',
          'Fixes a black frame between slides',
        ],
      );
    case 'downloading':
      return const OtaStatus(
        phase: 'downloading',
        version: '1.4.0',
        progress: 0.42,
      );
    case 'verifying':
      return const OtaStatus(phase: 'verifying', version: '1.4.0', progress: 1);
    case 'installing':
      return const OtaStatus(
        phase: 'installing',
        version: '1.4.0',
        progress: 0.65,
      );
    case 'reboot_pending':
      return const OtaStatus(phase: 'reboot_pending', version: '1.4.0');
    case 'confirming':
      return const OtaStatus(phase: 'confirming', version: '1.4.0');
    default:
      return null;
  }
}

void main() {
  WidgetsFlutterBinding.ensureInitialized();
  // flutter-pi (a Linux embedder) plays video through its GStreamer plugin;
  // video_player has no other Linux implementation.
  if (!kIsWeb && defaultTargetPlatform == TargetPlatform.linux) {
    FlutterpiVideoPlayer.registerWith();
  }
  FocusManager.instance.highlightStrategy = FocusHighlightStrategy.alwaysTouch;
  SystemChrome.setEnabledSystemUIMode(SystemUiMode.immersiveSticky);
  // On the appliance, "frame stats:" lines in nexiq-player's journal say
  // which screens miss 60 fps, and whether building or rasterizing is slow.
  if (!kIsWeb) logFrameStats();
  runApp(const NexiqPlayerApp());
  // The boot screen stays up until the player's first frame is on screen,
  // then hands over; the splash widget continues its bar from there.
  WidgetsBinding.instance.waitUntilFirstFrameRasterized
      .then((_) => endBootSplash());
}

class NexiqPlayerApp extends StatelessWidget {
  const NexiqPlayerApp({super.key});

  @override
  Widget build(BuildContext context) {
    return MaterialApp(
      title: 'NEXIQ Player',
      debugShowCheckedModeBanner: false,
      theme: ThemeData(
        useMaterial3: true,
        // Bundled (pubspec.yaml): the appliance image has no system fonts, so
        // any other family renders no text at all on the device.
        fontFamily: 'Inter',
        colorScheme: ColorScheme.fromSeed(seedColor: const Color(0xFF007AFF)),
        focusColor: Colors.transparent,
        highlightColor: Colors.transparent,
      ),
      home: const AppBootstrap(),
    );
  }
}

enum _AppPhase { splash, setup, player, otaPreview }

class AppBootstrap extends StatefulWidget {
  const AppBootstrap({super.key});

  @override
  State<AppBootstrap> createState() => _AppBootstrapState();
}

class _AppBootstrapState extends State<AppBootstrap> {
  final _daemon = DaemonService();
  _AppPhase _phase = _AppPhase.splash;
  PlayerState? _initialState;
  OtaStatus? _previewOta;
  String _power = '';
  bool _framePosted = false;

  /// Set once nexiqd has answered (or given up on); the splash then runs its
  /// bar to 100% and calls [_leaveSplash].
  _AppPhase? _nextPhase;

  /// Read once: the boot screen continues from where nexiq-splash left it.
  final double _splashStart = readSplashHandoff();

  @override
  void initState() {
    super.initState();
    final power = _webPowerPreview();
    if (power != null) {
      _power = power;
      return;
    }
    final preview = _webOtaPreview();
    if (preview != null && preview.phase != 'offered') {
      _previewOta = preview;
      _phase = _AppPhase.otaPreview;
      return;
    }
    _previewOta = preview;
    _daemon.state.addListener(_onState);
    _daemon.start();
    _bootstrap();
  }

  @override
  void dispose() {
    _daemon.state.removeListener(_onState);
    _daemon.dispose();
    super.dispose();
  }

  Future<void> _bootstrap() async {
    // No fixed delay: the splash's progress bar already carries the wait, and
    // it continues the U-Boot still, so the screen has been up since power-on.
    final state = await _daemon.firstState(const Duration(seconds: 30));

    if (!mounted) return;

    _initialState = state;
    setState(() {
      // ?setup=1 on the web preview walks the wizard again. Otherwise a
      // finished box goes straight to whatever is assigned.
      final forceSetup = kIsWeb && Uri.base.queryParameters['setup'] == '1';
      final startSetup = forceSetup || state == null || !state.setupComplete;
      _nextPhase = startSetup ? _AppPhase.setup : _AppPhase.player;
    });
  }

  /// Rebuilds for the power screen, the display switch and identify.
  void _onState() {
    if (!mounted) return;
    setState(() {
      final next = _daemon.state.value?.power ?? '';
      if (next.isEmpty || next == 'reboot' || next == 'shutdown') _power = next;
    });
  }

  void _leaveSplash() {
    if (!mounted || _nextPhase == null) return;
    setState(() => _phase = _nextPhase!);
    _reportFirstFrame();
  }

  /// Tells nexiqd, once, that the player painted something past the splash:
  /// after an update the OS keeps the new system only if it gets this far.
  void _reportFirstFrame() {
    if (_framePosted || kIsWeb) return;
    _framePosted = true;
    WidgetsBinding.instance.addPostFrameCallback((_) {
      _daemon.postFrame().catchError((_) => _framePosted = false);
    });
  }

  void _onSetupComplete() {
    setState(() => _phase = _AppPhase.player);
  }

  void _wake() {
    _daemon.postDisplay(true);
  }

  @override
  Widget build(BuildContext context) {
    if (_power == 'reboot' || _power == 'shutdown') {
      return PowerScreen(action: _power);
    }
    final state = _daemon.state.value;
    // Asleep: a black picture. A key or a tap wakes it, and so does the phone.
    if (state != null && !state.displayOn && _phase == _AppPhase.player) {
      return GestureDetector(
        behavior: HitTestBehavior.opaque,
        onTap: _wake,
        child: Focus(
          autofocus: true,
          onKeyEvent: (_, event) {
            if (event is KeyDownEvent) {
              _wake();
              return KeyEventResult.handled;
            }
            return KeyEventResult.ignored;
          },
          child: const ColoredBox(color: Colors.black),
        ),
      );
    }
    return _withNotices(_screen());
  }

  /// Identify, and a low-power notice, sit over whatever the screen is
  /// showing. The notice is the same small pill as "Updating content", so it
  /// reads on a playlist and on Settings.
  Widget _withNotices(Widget screen) {
    final state = _daemon.state.value;
    final low = state?.powerLow ?? false;
    final identifying = state != null && state.identifying(DateTime.now());
    if (!low && !identifying) return screen;
    return Stack(
      fit: StackFit.expand,
      children: [
        screen,
        if (identifying) IdentifyBanner(state: state),
        if (low) const Positioned(left: 48, bottom: 40, child: LowPowerPill()),
      ],
    );
  }

  Widget _screen() {
    switch (_phase) {
      case _AppPhase.splash:
        return SplashScreen(
          complete: _nextPhase != null,
          onFinished: _leaveSplash,
          startFill: _splashStart,
        );
      case _AppPhase.setup:
        return SetupScreen(
          daemon: _daemon,
          initialState: _initialState ?? PlayerState.empty,
          onComplete: _onSetupComplete,
          previewOta: _previewOta?.phase == 'offered' ? _previewOta : null,
        );
      case _AppPhase.player:
        return PlayerScreen(daemon: _daemon);
      case _AppPhase.otaPreview:
        return OtaScreen(ota: _previewOta!);
    }
  }
}
