import 'dart:async';
import 'dart:io';

import 'package:flutter/material.dart';
import 'package:flutterpi_gstreamer_video_player/flutterpi_gstreamer_video_player.dart';
import 'package:video_player/video_player.dart';
import 'package:video_player_platform_interface/video_player_platform_interface.dart';

import '../models/playlist.dart';

/// Makes the controller for a video item. `fallback` is the plain file, after
/// the ISP pipeline failed to start. `width` and `height` are the exact frame
/// the ISP should produce; omitted, that is the panel, at most 1080p.
typedef VideoOpener = VideoPlayerController Function(
  PlaylistItem item, {
  bool fallback,
  int? width,
  int? height,
});

/// The largest frame a Pi 4 or 5 is asked for.
const int kPanelCapWidth = 1920;
const int kPanelCapHeight = 1080;

/// The largest frame a Pi 3 or Zero 2 W is asked for, and what a stall falls
/// back to. At 1080p the Pi 3 dropped frames on every clip (a flicker) and
/// had no room left to draw Settings.
const int kSafeVideoWidth = 1280;
const int kSafeVideoHeight = 720;

/// Decode in hardware, then the Pi's ISP turns the frame into linear RGB
/// that VC4 can show without a copy. The frame fits inside the box and keeps
/// the clip's shape (square pixels): a fixed size stretched a portrait or
/// 4:3 clip. A clip already smaller than the box is not scaled up.
/// A file that this pipeline can't open is tried once as a plain file.
String hardwareVideoPipeline(
  String path, {
  int width = kPanelCapWidth,
  int height = kPanelCapHeight,
}) {
  final uri = Uri.file(path).toString();
  return 'uridecodebin uri="$uri" name=src ! '
      'v4l2convert output-io-mode=dmabuf-import capture-io-mode=dmabuf ! '
      'video/x-raw,format=BGRx,width=[2,$width],height=[2,$height],'
      'pixel-aspect-ratio=1/1 ! '
      'appsink sync=true name=sink';
}

/// Even, and inside the cap. The ISP wants an even size.
int _evenFrame(double value, int cap) {
  var n = value.round();
  if (n > cap) n = cap;
  if (n < 2) n = 2;
  if (n.isOdd) n -= 1;
  return n < 2 ? 2 : n;
}

bool? _smallPi;

/// A Pi 3 or Zero 2 W: the boards that can't move a 1080p frame through the
/// ISP and still draw the page at 60 fps.
bool smallPi({String model = '/proc/device-tree/model'}) {
  return _smallPi ??= () {
    try {
      final name = File(model).readAsStringSync();
      return name.contains('Raspberry Pi 3') || name.contains('Zero 2');
    } catch (_) {
      return false;
    }
  }();
}

/// The box a clip is fitted into: the panel, never larger than what this
/// board plays smoothly.
(int, int) panelVideoSize() {
  final capW = smallPi() ? kSafeVideoWidth : kPanelCapWidth;
  final capH = smallPi() ? kSafeVideoHeight : kPanelCapHeight;
  final views = WidgetsBinding.instance.platformDispatcher.views;
  if (views.isEmpty) return (capW, capH);
  final view = views.first;
  final logical = view.physicalSize / view.devicePixelRatio;
  return (_evenFrame(logical.width, capW), _evenFrame(logical.height, capH));
}

/// flutter-pi's GStreamer has no HTTP source: a clip plays only from the
/// cached file. Elsewhere (tests, a desktop run) it can stream.
bool get videoNeedsFile => VideoPlayerPlatform.instance is FlutterpiVideoPlayer;

/// The cached file when nexiqd has it (the player runs on the same device),
/// else the daemon's URL for it.
VideoPlayerController openVideo(
  PlaylistItem item, {
  bool fallback = false,
  int? width,
  int? height,
}) {
  final path = item.path;
  if (path != null && path.isNotEmpty) {
    if (!fallback && VideoPlayerPlatform.instance is FlutterpiVideoPlayer) {
      final panel = panelVideoSize();
      return FlutterpiVideoPlayerController.withGstreamerPipeline(
        hardwareVideoPipeline(
          path,
          width: width ?? panel.$1,
          height: height ?? panel.$2,
        ),
      );
    }
    return VideoPlayerController.file(File(path));
  }
  return VideoPlayerController.networkUrl(Uri.parse(item.url ?? ''));
}

// Widget removal cannot await controller.dispose(). A later VideoSlide still
// has to wait for those retired resources before allocating another decoder.
Future<void>? _decoderRelease;
Object? _decoderReleaseError;

Future<void> _retireDecoder(VideoPlayerController? controller) {
  final previous = _decoderRelease;
  if (controller == null) {
    final error = _decoderReleaseError;
    if (error != null) return Future.error(error);
    return previous ?? Future.value();
  }
  final release = Future.wait<void>([
    if (previous != null) previous,
    controller.dispose(),
  ]).then<void>((_) {});
  _decoderRelease = release;
  // Keep only pending work. A failed release prevents further allocations:
  // the platform may still own the decoder even after its widget is gone.
  unawaited(release.then((_) {
    if (identical(_decoderRelease, release)) _decoderRelease = null;
  }, onError: (Object error, StackTrace stack) {
    _decoderReleaseError = error;
    if (identical(_decoderRelease, release)) _decoderRelease = null;
  }));
  return release;
}

/// Plays one video to its end, letterboxed on black, then says so. A video
/// that cannot play says why instead, so the playlist moves on.
class VideoSlide extends StatefulWidget {
  const VideoSlide({
    super.key,
    required this.item,
    required this.onEnded,
    required this.onError,
    this.open = openVideo,
    this.playbackId,
  });

  final PlaylistItem item;
  final VoidCallback onEnded;
  final ValueChanged<String> onError;
  final VideoOpener open;
  final Object? playbackId;

  @override
  State<VideoSlide> createState() => _VideoSlideState();
}

class _VideoSlideState extends State<VideoSlide> {
  VideoPlayerController? _controller;
  Future<void> _handoff = Future.value();
  int _generation = 0;
  bool _done = false;
  // The first way failed before playing and the other way is being tried.
  bool _fellBack = false;
  // The picture stopped moving and this clip was opened again, once, smaller.
  bool _reopened = false;
  Timer? _stall;
  Duration _lastPos = Duration.zero;
  DateTime _lastMove = DateTime.now();

  @override
  void initState() {
    super.initState();
    _replace();
    _stall = Timer.periodic(const Duration(seconds: 2), (_) => _checkStall());
  }

  @override
  void didUpdateWidget(VideoSlide oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (oldWidget.playbackId != widget.playbackId ||
        oldWidget.item != widget.item) {
      _done = false;
      _fellBack = false;
      _reopened = false;
      _replace();
    }
  }

  void _replace({bool fallback = false, bool small = false}) {
    final generation = ++_generation;
    final old = _controller;
    _controller = null;
    old?.removeListener(_onChange);
    _handoff = _handoff.then((_) async {
      await _retireDecoder(old);
      if (!mounted || generation != _generation) return;
      final releaseError = _decoderReleaseError;
      if (releaseError != null) throw releaseError;
      final panel = panelVideoSize();
      final c = widget.open(widget.item,
          fallback: fallback,
          width: small ? kSafeVideoWidth : panel.$1,
          height: small ? kSafeVideoHeight : panel.$2);
      _controller = c;
      c.addListener(_onChange);
      _lastPos = Duration.zero;
      _lastMove = DateTime.now();
      setState(() {});
      unawaited(_start(c));
    }).catchError((Object error) {
      if (mounted && generation == _generation) {
        _finish(error: 'Could not prepare video: $error');
      }
    });
  }

  /// A clip can play, then the picture stops while the player still thinks
  /// it is running. Opening it again, at 720p, gets frames moving.
  /// Once: a second stall is the file, not a wedge.
  void _checkStall() {
    if (!mounted || _done || _reopened) return;
    final v = _controller?.value;
    if (v == null) return;
    if (!v.isInitialized || !v.isPlaying) return;
    if (v.position != _lastPos) {
      _lastPos = v.position;
      _lastMove = DateTime.now();
      return;
    }
    if (DateTime.now().difference(_lastMove) < const Duration(seconds: 6)) {
      return;
    }
    _reopened = true;
    debugPrint('video stalled; opening it again at 720p');
    _replace(fallback: _fellBack, small: true);
    setState(() {});
  }

  Future<void> _start(VideoPlayerController c) async {
    try {
      await c.initialize().timeout(const Duration(seconds: 10));
      if (!mounted || c != _controller) return;
      setState(() {});
      await c.setLooping(false);
      if (!mounted || c != _controller) return;
      await c.play();
    } catch (e) {
      if (c == _controller) _failed('$e');
    }
  }

  /// A video that fails before it plays is tried once the other way (the
  /// ISP pipeline can't take every file); after that the error stands.
  void _failed(String why) {
    if (_fellBack ||
        _done ||
        !mounted ||
        (_controller?.value.isPlaying ?? false)) {
      _finish(error: why);
      return;
    }
    _fellBack = true;
    _replace(fallback: true);
    setState(() {});
  }

  void _onChange() {
    final v = _controller?.value;
    if (v == null) return;
    if (v.hasError) {
      _failed(v.errorDescription ?? 'playback failed');
    } else if (v.isCompleted ||
        (v.isInitialized &&
            v.duration > Duration.zero &&
            v.position >= v.duration &&
            !v.isPlaying)) {
      _finish();
    }
  }

  void _finish({String? error}) {
    if (_done || !mounted) return;
    _done = true;
    if (error != null) {
      widget.onError(error);
    } else {
      widget.onEnded();
    }
  }

  @override
  void dispose() {
    _stall?.cancel();
    _generation++;
    _controller?.removeListener(_onChange);
    unawaited(_retireDecoder(_controller).catchError((Object error) {
      debugPrint('Could not release retired video: $error');
    }));
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final v = _controller?.value;
    return ColoredBox(
      color: Colors.black,
      child:
          v != null && v.isInitialized && v.size.width > 0 && v.size.height > 0
              ? SizedBox.expand(
                  child: FittedBox(
                    fit: BoxFit.contain,
                    child: SizedBox(
                      width: v.size.width,
                      height: v.size.height,
                      child: VideoPlayer(_controller!),
                    ),
                  ),
                )
              : const SizedBox.expand(),
    );
  }
}
