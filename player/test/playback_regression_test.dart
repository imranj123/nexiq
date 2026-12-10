import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nexiq_player/models/command.dart';
import 'package:nexiq_player/models/player_state.dart';
import 'package:nexiq_player/models/program.dart';
import 'package:nexiq_player/screens/player_screen.dart';
import 'package:nexiq_player/services/daemon.dart';
import 'package:video_player_platform_interface/video_player_platform_interface.dart';

class _DelayedPopDaemon extends DaemonService {
  final batches = <List<PlayRecord>>[];
  final pending = <Completer<void>>[];

  @override
  Future<void> postPop(List<PlayRecord> plays) {
    batches.add(List.of(plays));
    final done = Completer<void>();
    pending.add(done);
    return done.future;
  }

  void finishUploads() {
    for (final upload in pending) {
      if (!upload.isCompleted) upload.complete();
    }
  }
}

/// Decoder resources stay allocated until disposal, even after a clip ends.
class _DecoderPlatform extends VideoPlayerPlatform {
  final active = <int>{};
  final _events = <int, StreamController<VideoEvent>>{};
  var _next = 0;
  int peakActive = 0;
  Completer<void>? releaseGate;

  @override
  Future<void> init() async {}

  @override
  Future<int?> createWithOptions(VideoCreationOptions options) async {
    final id = _next++;
    active.add(id);
    if (active.length > peakActive) peakActive = active.length;
    final events = StreamController<VideoEvent>();
    _events[id] = events;
    events.add(VideoEvent(
      eventType: VideoEventType.initialized,
      duration: const Duration(minutes: 1),
      size: const Size(1280, 720),
    ));
    return id;
  }

  @override
  Stream<VideoEvent> videoEventsFor(int playerId) => _events[playerId]!.stream;

  @override
  Future<void> dispose(int playerId) async {
    final gate = releaseGate;
    if (gate != null) await gate.future;
    active.remove(playerId);
    await _events.remove(playerId)?.close();
  }

  @override
  Future<void> play(int playerId) async {}

  @override
  Future<void> pause(int playerId) async {}

  @override
  Future<void> setLooping(int playerId, bool looping) async {}

  @override
  Future<void> setVolume(int playerId, double volume) async {}

  @override
  Future<void> setPlaybackSpeed(int playerId, double speed) async {}

  @override
  Future<void> seekTo(int playerId, Duration position) async {}

  @override
  Future<Duration> getPosition(int playerId) async => Duration.zero;

  @override
  Future<void> setMixWithOthers(bool mixWithOthers) async {}

  @override
  Widget buildViewWithOptions(VideoViewOptions options) =>
      const ColoredBox(color: Colors.blue);
}

Program _program(List<Map<String, dynamic>> items) => Program.fromJson({
      'manifest_version': 1,
      'target': {'kind': 'playlist', 'ref': 'pl'},
      'playlists': {
        'pl': {'name': 'Loop', 'items': items},
      },
      'assets': {
        'v1': {'kind': 'video', 'path': '/cache/first'},
        'v2': {'kind': 'video', 'path': '/cache/second'},
      },
    });

Map<String, dynamic> _text(String id) => {
      'item_id': id,
      'kind': 'layout',
      'slide': {'title': id},
      'duration_ms': 1000,
    };

Map<String, dynamic> _video(String id) => {
      'item_id': id,
      'kind': 'video',
      'asset': id,
      'duration_ms': 60000,
    };

void main() {
  testWidgets('video through a still slide waits for the retired decoder',
      (tester) async {
    final original = VideoPlayerPlatform.instance;
    final platform = _DecoderPlatform();
    VideoPlayerPlatform.instance = platform;
    final daemon = DaemonService();
    daemon.state.value = PlayerState.fromJson(const {'cloud_online': true});
    daemon.program.value = _program([_video('v1')]);
    try {
      await tester.pumpWidget(MaterialApp(home: PlayerScreen(daemon: daemon)));
      await tester.pump();
      expect(platform.active, hasLength(1));
      platform.releaseGate = Completer<void>();
      daemon.program.value = _program([_text('still')]);
      await tester.pump();
      daemon.program.value = _program([_video('v2')]);
      await tester.pump();
      await tester.pump();
      expect(platform.peakActive, 1,
          reason: 'unmounted video disposal is still holding the decoder');
      platform.releaseGate!.complete();
      await tester.pump();
      await tester.pump();
      expect(platform.active, hasLength(1));
    } finally {
      final gate = platform.releaseGate;
      if (gate != null && !gate.isCompleted) gate.complete();
      await tester.pumpWidget(const SizedBox());
      await tester.pump();
      await tester.runAsync(() async {
        await Future<void>.delayed(Duration.zero);
      });
      daemon.dispose();
      VideoPlayerPlatform.instance = original;
    }
  });
  testWidgets('proof-of-play timer never uploads a batch twice while pending',
      (tester) async {
    final daemon = _DelayedPopDaemon();
    daemon.state.value = PlayerState.fromJson(const {'cloud_online': true});
    daemon.program.value = _program([_text('first'), _text('second')]);
    await tester.pumpWidget(MaterialApp(
      home: PlayerScreen(
        daemon: daemon,
        popEvery: const Duration(seconds: 1),
      ),
    ));
    try {
      await tester.pump(const Duration(seconds: 1));
      await tester.pump(const Duration(seconds: 1));
      expect(daemon.batches, hasLength(1));
      final firstItem = daemon.batches.single.first.itemId;
      await tester.pump(const Duration(seconds: 1));
      expect(daemon.batches, hasLength(1),
          reason:
              'the first upload of $firstItem is still awaiting a response');
    } finally {
      await tester.pumpWidget(const SizedBox());
      daemon.finishUploads();
      await tester.pump();
      daemon.dispose();
    }
  });

  testWidgets(
      'replacing video disposes the outgoing decoder before opening next',
      (tester) async {
    final original = VideoPlayerPlatform.instance;
    final platform = _DecoderPlatform();
    VideoPlayerPlatform.instance = platform;
    final daemon = DaemonService();
    daemon.state.value = PlayerState.fromJson(const {'cloud_online': true});
    daemon.program.value = _program([_video('v1')]);
    try {
      await tester.pumpWidget(MaterialApp(home: PlayerScreen(daemon: daemon)));
      await tester.pump();
      expect(platform.active, hasLength(1));
      daemon.program.value = _program([_video('v2')]);
      await tester.pump();
      await tester.pump();
      expect(platform.peakActive, 1,
          reason: 'Pi hardware decoders must not overlap during a crossfade');
      expect(platform.active, hasLength(1));
    } finally {
      await tester.pumpWidget(const SizedBox());
      await tester.pump();
      await tester.runAsync(() async {
        await Future<void>.delayed(Duration.zero);
      });
      daemon.dispose();
      VideoPlayerPlatform.instance = original;
    }
  });

  testWidgets('clearing content releases a hidden video decoder immediately',
      (tester) async {
    final original = VideoPlayerPlatform.instance;
    final platform = _DecoderPlatform();
    VideoPlayerPlatform.instance = platform;
    final daemon = DaemonService();
    daemon.state.value = PlayerState.fromJson(const {'cloud_online': true});
    daemon.program.value = _program([_video('v1')]);
    try {
      await tester.pumpWidget(MaterialApp(home: PlayerScreen(daemon: daemon)));
      await tester.pump();
      expect(platform.active, hasLength(1));
      daemon.program.value = Program.none;
      await tester.pump();
      await tester.pump();
      await tester.runAsync(() async {
        await Future<void>.delayed(Duration.zero);
      });
      expect(platform.active, isEmpty,
          reason: 'the empty-content page must not keep hidden playback alive');
    } finally {
      await tester.pumpWidget(const SizedBox());
      await tester.pump();
      await tester.runAsync(() async {
        await Future<void>.delayed(Duration.zero);
      });
      daemon.dispose();
      VideoPlayerPlatform.instance = original;
    }
  });
}
