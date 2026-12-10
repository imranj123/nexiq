import 'dart:async';

import 'package:flutter/foundation.dart';
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';

import '../models/link_status.dart';
import '../models/ota_state.dart';
import '../models/player_state.dart';
import '../models/command.dart';
import '../models/program.dart';
import '../services/daemon.dart';
import '../services/remote_keys.dart';
import '../theme/tv.dart';
import '../widgets/playlist_slide.dart';
import '../widgets/slide_image.dart';
import '../widgets/video_slide.dart';
import 'empty_content_screen.dart';
import 'link_screen.dart';
import 'ota_screen.dart';
import 'settings_screen.dart';

class PlayerScreen extends StatefulWidget {
  const PlayerScreen({
    super.key,
    required this.daemon,
    this.popEvery,
    this.videoOpener = openVideo,
  });

  final DaemonService daemon;

  /// Makes video controllers (tests fake the engine).
  final VideoOpener videoOpener;

  /// How often finished plays are sent to the daemon (tests shorten it).
  final Duration? popEvery;

  @override
  State<PlayerScreen> createState() => _PlayerScreenState();
}

class _PlayerScreenState extends State<PlayerScreen> {
  PlayerState? _state;
  List<Slide> _slides = const [];
  int _index = 0;
  // Counts slides shown, so a one-item playlist starts its video again.
  int _shown = 0;
  // A new program came in: the "Updating content" pill shows for a moment.
  bool _changing = false;
  Timer? _changeTimer;
  DateTime? _slideStarted;
  Timer? _slideTimer;
  Timer? _popTimer;
  // "No internet" only once the box has been offline a while (LinkGrace).
  final _linkGrace = LinkGrace();
  Timer? _graceTimer;
  StreamSubscription<PlayerCommand>? _commands;
  final List<PlayRecord> _plays = [];
  String _signature = '';
  bool _known = false;
  bool _settings = false;
  bool _uploadingPlays = false;
  String? _videoError;

  @override
  void initState() {
    super.initState();
    widget.daemon.state.addListener(_onState);
    widget.daemon.program.addListener(_onProgram);
    _commands = widget.daemon.commands.listen(_onCommand);
    _popTimer = Timer.periodic(
        widget.popEvery ?? const Duration(seconds: 30), (_) => _flushPlays());
    _onState();
    _onProgram();
  }

  @override
  void dispose() {
    widget.daemon.state.removeListener(_onState);
    widget.daemon.program.removeListener(_onProgram);
    _commands?.cancel();
    _slideTimer?.cancel();
    _popTimer?.cancel();
    _graceTimer?.cancel();
    _changeTimer?.cancel();
    _endSlide();
    _flushPlays();
    super.dispose();
  }

  void _onState() {
    if (mounted) setState(() => _state = widget.daemon.state.value);
  }

  void _onCommand(PlayerCommand command) {
    if (command.name == 'refresh') {
      // Drop decoded images so re-published media shows its new bytes.
      PaintingBinding.instance.imageCache.clear();
      _known = false;
      _onProgram();
      return;
    }
    if (command.name == 'key') _onRemote('${command.args['key']}');
  }

  /// The phone remote. Arrows, OK and Back are the keyboard. Settings opens
  /// the same screens a keyboard reaches; Home leaves them.
  void _onRemote(String key) {
    if (!mounted) return;
    switch (key) {
      case 'settings':
        _openSettings();
        return;
      case 'home':
        _closeSettings();
        return;
      default:
        pressRemoteKey(key);
    }
  }

  /// Settings covers the whole screen, so what played under it stops: a
  /// video decoding behind an opaque page took the Pi 3's GPU from Settings.
  void _openSettings() {
    if (_state == null || _settings) return;
    _slideTimer?.cancel();
    _endSlide();
    setState(() => _settings = true);
  }

  void _closeSettings() {
    if (!_settings) return;
    setState(() {
      _settings = false;
      _shown++;
      _videoError = null;
    });
    _startSlide();
  }

  /// What can play now. A video waits for its file where the screen can't
  /// stream: opening its URL failed, and the retry flashed the picture.
  /// Nothing else ready: the videos stay, and the screen waits in black.
  List<Slide> _playable(List<Slide> slides) {
    if (!videoNeedsFile) return slides;
    final ready = [
      for (final s in slides)
        if (!s.item.isVideo || (s.item.path ?? '').isNotEmpty) s,
    ];
    return ready.isEmpty ? slides : ready;
  }

  void _onProgram() {
    final program = widget.daemon.program.value;
    final slides = _playable(program.slides());
    final signature = program.signature;
    if (_known && signature == _signature) return;
    _known = true;
    _signature = signature;
    // Already empty, and still empty: show the instructions.
    if (_slides.isEmpty && slides.isEmpty) {
      if (mounted) setState(() {});
      return;
    }
    _slideTimer?.cancel();
    _endSlide();
    // Straight in, like a channel change: the new first slide crossfades over
    // the old one. A hold on "Updating this display", with a spinner and a
    // full-screen fade, flickered on a Pi 3, twice when the media arrived a
    // moment after the playlist.
    setState(() {
      _slides = slides;
      _index = 0;
      _shown++;
      _videoError = null;
      _changing = true;
    });
    _changeTimer?.cancel();
    _changeTimer = Timer(const Duration(milliseconds: 2400), () {
      if (mounted) setState(() => _changing = false);
    });
    if (slides.isNotEmpty) _startSlide();
  }

  void _startSlide() {
    _slideTimer?.cancel();
    if (_slides.isEmpty || _settings) return;
    _slideStarted = DateTime.now();
    // A video plays to its end (VideoSlide says when); the timer is only a
    // safety net against a video that never reports it.
    final slide = _slides[_index];
    // A layout stays up. Its zones (a playlist beside a menu) advance on
    // their own. Restarting the whole layout every few seconds flashed the
    // picture and never moved on to the next one.
    final loneLayout = _slides.length == 1 && slide.item.kind == 'layout';
    if (slide.item.isVideo) {
      _slideTimer = Timer(const Duration(hours: 4), _advance);
    } else if (!loneLayout) {
      _slideTimer = Timer(Duration(milliseconds: slide.durationMs), _advance);
    }
    // After the frame: this can run in initState, before context may be read.
    WidgetsBinding.instance.addPostFrameCallback((_) => _preloadNext());
  }

  /// Decodes the next slide's picture while this one shows, so its crossfade
  /// has it ready. Without it the first round of an image playlist flickered
  /// on a Pi 3: each image loaded only as it faded in.
  void _preloadNext() {
    if (_slides.length < 2 || !mounted) return;
    final next = _slides[(_index + 1) % _slides.length];
    final image = slideImage(next.item, width: screenPixelWidth(context));
    if (image != null) {
      precacheImage(image, context, onError: (_, __) {});
    }
  }

  /// Moves to the next slide, recording this one's play.
  void _advance({String outcome = 'played'}) {
    _slideTimer?.cancel();
    if (!mounted || _slides.isEmpty) return;
    _endSlide(outcome: outcome);
    setState(() {
      _index = (_index + 1) % _slides.length;
      _shown++;
      _videoError = null;
    });
    _startSlide();
  }

  /// Records the slide on screen as played for as long as it was.
  void _endSlide({String outcome = 'played'}) {
    final started = _slideStarted;
    _slideStarted = null;
    if (started == null || _slides.isEmpty || _index >= _slides.length) return;
    final slide = _slides[_index];
    _plays.add(PlayRecord(
      startedAt: started,
      durationMs: DateTime.now().difference(started).inMilliseconds,
      outcome: outcome,
      playlistId: slide.playlistId,
      itemId: slide.itemId,
      layoutId: slide.layoutId,
      assetId: slide.assetId,
    ));
  }

  Future<void> _flushPlays() async {
    if (_plays.isEmpty || _uploadingPlays) return;
    _uploadingPlays = true;
    final batch = List<PlayRecord>.of(_plays.take(200));
    try {
      await widget.daemon.postPop(batch);
      _plays.removeRange(0, batch.length);
    } catch (_) {
      // Kept for the next round; cap what waits in memory.
      if (_plays.length > 2000) _plays.removeRange(0, _plays.length - 2000);
    } finally {
      _uploadingPlays = false;
    }
  }

  /// Web preview has no network, so the empty screen stays reachable there.
  String? _idleLink() {
    if (kIsWeb) return null;
    if (!widget.daemon.connected.value && _state != null) return boxUnreachable;
    final state = _state;
    if (state == null) return null;
    return linkMessage(
      daemonDown: false,
      wifi: state.wifiConnected || state.cloudOnline,
      cloud: state.cloudOnline,
    );
  }

  @override
  Widget build(BuildContext context) {
    return Focus(
      autofocus: true,
      onKeyEvent: (_, event) {
        if (event is! KeyDownEvent) return KeyEventResult.ignored;
        if (event.logicalKey == LogicalKeyboardKey.settings) {
          _openSettings();
          return KeyEventResult.handled;
        }
        if (event.logicalKey == LogicalKeyboardKey.goHome) {
          _closeSettings();
          return KeyEventResult.handled;
        }
        return KeyEventResult.ignored;
      },
      child: _screen(),
    );
  }

  Widget _screen() {
    final ota = _state?.ota;
    if (otaTakesOver(ota, screenBusy: _slides.isNotEmpty)) {
      return OtaScreen(ota: ota!);
    }
    // Settings is opaque: nothing is kept playing, or drawn, behind it.
    if (_settings && _state != null) {
      return SettingsScreen(
        key: const ValueKey('settings'),
        daemon: widget.daemon,
        state: _state!,
        onClose: _closeSettings,
      );
    }
    return _stage();
  }

  /// A clip that failed while it was the only thing to show is tried again
  /// after a pause. At once, a broken file reopened the decoder in a loop.
  void _videoFailed(Slide slide, String reason) {
    debugPrint('video ${slide.assetId}: $reason');
    if (_slides.length > 1) {
      _advance(outcome: 'error');
      return;
    }
    setState(
        () => _videoError = 'Video couldn’t play. Retrying in 15 seconds…');
    _slideTimer?.cancel();
    _slideTimer =
        Timer(const Duration(seconds: 15), () => _advance(outcome: 'error'));
  }

  Widget _stage() {
    if (_slides.isEmpty) {
      final now = DateTime.now();
      final message = _linkGrace.shown(_idleLink(), now);
      final wait = _linkGrace.untilShown(now);
      if (wait != null && _graceTimer == null) {
        _graceTimer = Timer(wait, () {
          _graceTimer = null;
          if (mounted) setState(() {});
        });
      }
      if (message != null) {
        return LinkScreen(key: ValueKey('link-$message'), message: message);
      }
      if (_state == null) {
        return const ColoredBox(key: ValueKey('boot'), color: Colors.black);
      }
      return EmptyContentScreen(
        key: const ValueKey('empty'),
        state: _state!,
        onSettings: _openSettings,
      );
    }

    final slide = _slides[_index];
    final waiting =
        slide.item.isVideo && videoNeedsFile && (slide.item.path ?? '').isEmpty;
    final ota = _state?.ota;
    return KeyedSubtree(
      key: const ValueKey('playing'),
      child: Scaffold(
        backgroundColor: Colors.black,
        body: Stack(fit: StackFit.expand, children: [
          if (waiting || _videoError != null)
            Center(
                child: RepaintBoundary(
                    child: Column(
              mainAxisSize: MainAxisSize.min,
              children: [
                const CircularProgressIndicator(color: Colors.white),
                const SizedBox(height: 24),
                Text(_videoError ?? 'Waiting for the video to download…',
                    style: const TextStyle(fontSize: 24, color: Colors.white)),
                const SizedBox(height: 12),
                const Text('Settings is available from your remote.',
                    style: TextStyle(fontSize: 18, color: Colors.white70)),
              ],
            )))
          else if (slide.item.isVideo)
            VideoSlide(
              key: const ValueKey('playback-video'),
              playbackId: _shown,
              item: slide.item,
              open: widget.videoOpener,
              onEnded: _advance,
              onError: (reason) => _videoFailed(slide, reason),
            )
          else
            AnimatedSwitcher(
              // Layouts may own video decoders, so only still-image slides
              // crossfade. State changes and video transitions are immediate.
              duration:
                  slide.item.kind == 'layout' ? Duration.zero : TvMotion.slide,
              child: PlaylistSlide(
                key: ValueKey(slide.item.kind == 'layout'
                    ? 'layout-${slide.layoutId}'
                    : '${slide.itemId}-$_index-$_shown'),
                item: slide.item,
              ),
            ),
          Positioned(
              right: 48,
              bottom: 40,
              child: _ChangePill(shown: _changing || waiting)),
          if (ota != null && otaDownloadShown(ota))
            Positioned(left: 48, bottom: 40, child: _UpdatePill(ota: ota)),
        ]),
      ),
    );
  }
}

/// "Downloading update · 42%" over content that keeps playing. No spinner:
/// the number moves, and the page under it isn't redrawn every frame.
class _UpdatePill extends StatelessWidget {
  const _UpdatePill({required this.ota});

  final OtaStatus ota;

  @override
  Widget build(BuildContext context) {
    return IgnorePointer(
      child: RepaintBoundary(
        child: DecoratedBox(
          decoration: BoxDecoration(
            color: const Color(0xE61C1C1E),
            borderRadius: BorderRadius.circular(24),
          ),
          child: Padding(
            padding: const EdgeInsets.symmetric(horizontal: 18, vertical: 12),
            child: Row(mainAxisSize: MainAxisSize.min, children: [
              const Icon(Icons.system_update_alt,
                  size: 18, color: Colors.white),
              const SizedBox(width: 12),
              Text(
                otaDownloadLabel(ota),
                style: const TextStyle(
                  fontSize: 18,
                  fontWeight: FontWeight.w500,
                  color: Colors.white,
                  decoration: TextDecoration.none,
                ),
              ),
            ]),
          ),
        ),
      ),
    );
  }
}

/// "Updating content", small, over the new content while it crossfades in:
/// something shows the change happened, without the full-screen hold that
/// flickered on a Pi 3. Its own layer; its spinner stops once it's gone.
class _ChangePill extends StatelessWidget {
  const _ChangePill({required this.shown});

  final bool shown;

  @override
  Widget build(BuildContext context) {
    return IgnorePointer(
      child: AnimatedOpacity(
        opacity: shown ? 1 : 0,
        duration: const Duration(milliseconds: 300),
        child: TickerMode(
          enabled: shown,
          child: RepaintBoundary(
            child: DecoratedBox(
              decoration: BoxDecoration(
                color: const Color(0xE61C1C1E),
                borderRadius: BorderRadius.circular(24),
              ),
              child: const Padding(
                padding: EdgeInsets.symmetric(horizontal: 18, vertical: 12),
                child: Row(mainAxisSize: MainAxisSize.min, children: [
                  SizedBox(
                    width: 16,
                    height: 16,
                    child: CircularProgressIndicator(
                        strokeWidth: 2, color: Colors.white),
                  ),
                  SizedBox(width: 12),
                  Text(
                    'Updating content',
                    style: TextStyle(
                      fontSize: 18,
                      fontWeight: FontWeight.w500,
                      color: Colors.white,
                      decoration: TextDecoration.none,
                    ),
                  ),
                ]),
              ),
            ),
          ),
        ),
      ),
    );
  }
}
