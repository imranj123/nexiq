import 'dart:async';
import 'dart:io';

import 'package:flutter/material.dart';
import 'package:flutterpi_gstreamer_video_player/flutterpi_gstreamer_video_player.dart';
import 'package:video_player/video_player.dart';
import 'package:video_player_platform_interface/video_player_platform_interface.dart';

import '../models/playlist.dart';

/// Makes the controller for a video item; `fallback` is the second try,
/// after the first way failed to start.
typedef VideoOpener = VideoPlayerController Function(PlaylistItem item,
    {bool fallback});

/// Decode in hardware, then the Pi's ISP turns the frame into linear RGB
/// that VC4 can show without a copy. A CPU copy of every 1080p frame is what
/// froze a clip after it had been playing. On the Pi 3 that full-size frame
/// still played, then locked to about 20 fps and stalled, so the ISP scales
/// anything larger than 720p down (same 16:9). A file that this pipeline
/// can't open is tried once as a plain file.
String hardwareVideoPipeline(String path) {
  final uri = Uri.file(path).toString();
  return 'uridecodebin uri="$uri" name=src ! '
      'v4l2convert output-io-mode=dmabuf-import capture-io-mode=dmabuf ! '
      'video/x-raw,format=BGRx,width=[2,1280],height=[2,720] ! '
      'appsink sync=true name=sink';
}

/// The cached file when nexiqd has it (the player runs on the same device),
/// else the daemon's URL for it.
VideoPlayerController openVideo(PlaylistItem item, {bool fallback = false}) {
  final path = item.path;
  if (path != null && path.isNotEmpty) {
    if (!fallback && VideoPlayerPlatform.instance is FlutterpiVideoPlayer) {
      return FlutterpiVideoPlayerController.withGstreamerPipeline(
        hardwareVideoPipeline(path),
      );
    }
    return VideoPlayerController.file(File(path));
  }
  return VideoPlayerController.networkUrl(Uri.parse(item.url ?? ''));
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
  });

  final PlaylistItem item;
  final VoidCallback onEnded;
  final ValueChanged<String> onError;
  final VideoOpener open;

  @override
  State<VideoSlide> createState() => _VideoSlideState();
}

class _VideoSlideState extends State<VideoSlide> {
  late VideoPlayerController _controller;
  bool _done = false;
  // The first way failed before playing and the other way is being tried.
  bool _fellBack = false;
  // The picture stopped moving and this clip was opened again, once.
  bool _reopened = false;
  Timer? _stall;
  Duration _lastPos = Duration.zero;
  DateTime _lastMove = DateTime.now();

  @override
  void initState() {
    super.initState();
    _controller = widget.open(widget.item)..addListener(_onChange);
    _stall = Timer.periodic(const Duration(seconds: 2), (_) => _checkStall());
    _start();
  }

  /// A Pi 3 clip can play, then the picture stops while the player still
  /// thinks it is running. Opening it again gets frames moving. Once: a
  /// second stall is the file, not a wedge.
  void _checkStall() {
    if (!mounted || _done || _reopened) return;
    final v = _controller.value;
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
    debugPrint('video stalled; opening it again');
    final old = _controller..removeListener(_onChange);
    _controller = widget.open(widget.item, fallback: _fellBack)
      ..addListener(_onChange);
    old.dispose();
    _lastPos = Duration.zero;
    _lastMove = DateTime.now();
    setState(() {});
    _start();
  }

  Future<void> _start() async {
    final c = _controller;
    try {
      await c.initialize();
      if (!mounted || c != _controller) return;
      setState(() {});
      await c.setLooping(false);
      await c.play();
    } catch (e) {
      if (c == _controller) _failed('$e');
    }
  }

  /// A video that fails before it plays is tried once the other way (the
  /// ISP pipeline can't take every file); after that the error stands.
  void _failed(String why) {
    if (_fellBack || _done || !mounted || _controller.value.isPlaying) {
      _finish(error: why);
      return;
    }
    _fellBack = true;
    final old = _controller..removeListener(_onChange);
    _controller = widget.open(widget.item, fallback: true)
      ..addListener(_onChange);
    old.dispose();
    setState(() {});
    _start();
  }

  void _onChange() {
    final v = _controller.value;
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
    _controller.removeListener(_onChange);
    _controller.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final v = _controller.value;
    return ColoredBox(
      color: Colors.black,
      child: v.isInitialized && v.size.width > 0 && v.size.height > 0
          ? SizedBox.expand(
              child: FittedBox(
                fit: BoxFit.contain,
                child: SizedBox(
                  width: v.size.width,
                  height: v.size.height,
                  child: VideoPlayer(_controller),
                ),
              ),
            )
          : const SizedBox.expand(),
    );
  }
}
