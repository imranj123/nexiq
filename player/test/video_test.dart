import 'dart:io';
import 'dart:async';
import 'dart:convert';

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';
import 'package:nexiq_player/models/player_state.dart';
import 'package:nexiq_player/models/playlist.dart';
import 'package:nexiq_player/models/program.dart';
import 'package:nexiq_player/screens/player_screen.dart';
import 'package:nexiq_player/services/daemon.dart';
import 'package:nexiq_player/widgets/video_slide.dart';
import 'package:video_player/video_player.dart';
import 'package:video_player_platform_interface/video_player_platform_interface.dart';

/// Stands in for GStreamer: each video reports it is ready, then waits for
/// the test to end it or fail it.
class FakeVideoPlatform extends VideoPlayerPlatform {
  final sources = <DataSource>[];
  final _events = <int, StreamController<VideoEvent>>{};
  final playing = <int>{};
  var _next = 0;

  /// Refuses every video whose uri contains this.
  String? failOn;

  @override
  Future<void> init() async {}

  @override
  Future<int?> createWithOptions(VideoCreationOptions options) async {
    final id = _next++;
    sources.add(options.dataSource);
    final events = StreamController<VideoEvent>();
    _events[id] = events;
    final uri = options.dataSource.uri ?? '';
    if (failOn != null && uri.contains(failOn!)) {
      events.addError(PlatformException(
          code: 'VideoError', message: 'no decoder for $uri'));
    } else {
      events.add(VideoEvent(
        eventType: VideoEventType.initialized,
        duration: const Duration(seconds: 5),
        size: const Size(1920, 1080),
      ));
    }
    return id;
  }

  @override
  Stream<VideoEvent> videoEventsFor(int playerId) => _events[playerId]!.stream;

  /// Plays the video out.
  void complete(int playerId) {
    playing.remove(playerId);
    _events[playerId]!.add(VideoEvent(eventType: VideoEventType.completed));
  }

  @override
  Future<void> play(int playerId) async => playing.add(playerId);

  @override
  Future<void> pause(int playerId) async => playing.remove(playerId);

  @override
  Future<void> dispose(int playerId) async {
    playing.remove(playerId);
    await _events.remove(playerId)?.close();
  }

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

// Controller disposal completes asynchronously; the replacement must wait
// for it instead of allocating a second hardware decoder immediately.
Future<void> pumpVideo(WidgetTester tester) async {
  await tester.pump();
  await tester.runAsync(() async {
    await Future<void>.delayed(Duration.zero);
  });
  await tester.pump();
}

void main() {
  test('the hardware pipeline asks the ISP for linear RGB of this file', () {
    final pipeline = hardwareVideoPipeline('/data/nexiq/cache/ab12');
    expect(
      pipeline,
      'uridecodebin uri="file:///data/nexiq/cache/ab12" name=src ! '
      'v4l2convert output-io-mode=dmabuf-import capture-io-mode=dmabuf ! '
      'video/x-raw,format=BGRx,width=[2,1920],height=[2,1080],'
      'pixel-aspect-ratio=1/1 ! '
      'appsink sync=true name=sink',
    );
    expect(
      hardwareVideoPipeline('/data/nexiq/cache/ab12', width: 1280, height: 720),
      contains('width=[2,1280],height=[2,720]'),
    );
    expect(
      hardwareVideoPipeline('/data/my clip.mp4'),
      contains('uri="file:///data/my%20clip.mp4"'),
    );
  });

  late FakeVideoPlatform platform;

  setUp(() {
    platform = FakeVideoPlatform();
    VideoPlayerPlatform.instance = platform;
  });

  testWidgets('a video the first way fails is tried once the other way',
      (tester) async {
    final opened = <bool>[];
    final said = <String>[];
    platform.failOn = 'hardware';
    VideoPlayerController open(PlaylistItem item,
        {bool fallback = false, int? width, int? height}) {
      opened.add(fallback);
      return fallback
          ? VideoPlayerController.file(File(item.path!))
          : VideoPlayerController.networkUrl(Uri.parse('http://hardware/x'));
    }

    await tester.pumpWidget(MaterialApp(
      home: VideoSlide(
        item: const PlaylistItem(
            durationSec: 10, kind: 'video', path: '/data/nexiq/cache/ab12'),
        open: open,
        onEnded: () => said.add('ended'),
        onError: (e) => said.add('error: $e'),
      ),
    ));
    await tester.pump();
    await tester.pump();
    await pumpVideo(tester);
    expect(opened, [false, true]);
    expect(said, isEmpty, reason: 'the second way plays');
    expect(platform.sources.last.uri, 'file:///data/nexiq/cache/ab12');
  });

  group('VideoSlide', () {
    Future<List<String>> show(WidgetTester tester, PlaylistItem item) async {
      final said = <String>[];
      await tester.pumpWidget(MaterialApp(
        home: VideoSlide(
          item: item,
          onEnded: () => said.add('ended'),
          onError: (e) => said.add('error: $e'),
        ),
      ));
      await tester.pump();
      return said;
    }

    testWidgets('plays the cached file, and says when it ends', (tester) async {
      final said = await show(
        tester,
        const PlaylistItem(
          durationSec: 10,
          kind: 'video',
          url: 'http://127.0.0.1:8090/v1/player/assets/a1',
          path: '/data/nexiq/cache/ab12',
        ),
      );
      expect(platform.sources.single.sourceType, DataSourceType.file);
      expect(platform.sources.single.uri, 'file:///data/nexiq/cache/ab12');
      expect(platform.playing, {0});
      expect(find.byType(FittedBox), findsOneWidget);
      expect(said, isEmpty);

      platform.complete(0);
      await tester.pump();
      expect(said, ['ended']);

      // Said once, however many updates follow.
      platform.complete(0);
      await tester.pump();
      expect(said, ['ended']);
      await tester.pumpWidget(const SizedBox());
    });

    testWidgets('streams from the daemon when nothing is cached',
        (tester) async {
      await show(
        tester,
        const PlaylistItem(
          durationSec: 10,
          kind: 'video',
          url: 'http://127.0.0.1:8090/v1/player/assets/a1',
        ),
      );
      expect(platform.sources.single.sourceType, DataSourceType.network);
      expect(platform.sources.single.uri,
          'http://127.0.0.1:8090/v1/player/assets/a1');
      await tester.pumpWidget(const SizedBox());
    });

    testWidgets('a video that cannot play says why', (tester) async {
      platform.failOn = 'broken';
      final said = await show(
        tester,
        const PlaylistItem(durationSec: 10, kind: 'video', path: '/broken'),
      );
      await pumpVideo(tester);
      expect(said.single, startsWith('error: '));
      expect(said.single, contains('no decoder'));
      await tester.pumpWidget(const SizedBox());
    });
  });

  group('PlayerScreen', () {
    Map<String, dynamic> program(List<Map<String, dynamic>> items) => {
          'manifest_version': 1,
          'target': {'kind': 'playlist', 'ref': 'pl'},
          'playlists': {
            'pl': {'name': 'Loop', 'items': items},
          },
          'assets': {
            'v1': {
              'kind': 'video',
              'name': 'promo.mp4',
              'url': 'http://127.0.0.1:8090/v1/player/assets/v1',
              'path': '/cache/v1',
            },
            'v2': {
              'kind': 'video',
              'name': 'broken.mp4',
              'url': 'http://127.0.0.1:8090/v1/player/assets/v2',
              'path': '/cache/broken',
            },
          },
        };

    Future<(DaemonService, List<Map<String, dynamic>>)> start(
        WidgetTester tester, List<Map<String, dynamic>> items) async {
      final pops = <Map<String, dynamic>>[];
      final daemon = DaemonService(
        client: MockClient((req) async {
          if (req.url.path == '/v1/player/pop') {
            pops.addAll([
              for (final e in ((jsonDecode(req.body) as Map)['events'] as List))
                Map<String, dynamic>.from(e as Map)
            ]);
          }
          return http.Response('', 204);
        }),
      );
      daemon.state.value = PlayerState.fromJson(const {'cloud_online': true});
      daemon.program.value = Program.fromJson(program(items));
      await tester.pumpWidget(MaterialApp(
        home: PlayerScreen(
          daemon: daemon,
          popEvery: const Duration(seconds: 1),
        ),
      ));
      // The standby page fades out, the first slide in.
      await tester.pump(const Duration(milliseconds: 900));
      await tester.pump();
      return (daemon, pops);
    }

    // Changing a screen's playlist flickered on a Pi 3: each new program
    // showed "Updating this display" with a spinner and faded the whole
    // screen, twice when the media arrived a moment later.
    testWidgets('a new playlist crossfades straight in, like a channel change',
        (tester) async {
      final (daemon, _) = await start(tester, [
        {
          'item_id': 'a',
          'kind': 'layout',
          'slide': {'title': 'Before'},
          'duration_ms': 60000
        },
      ]);
      expect(find.text('Before'), findsOneWidget);
      daemon.program.value = Program.fromJson(program([
        {
          'item_id': 'b',
          'kind': 'layout',
          'slide': {'title': 'After'},
          'duration_ms': 60000
        },
      ]));
      await tester.pump();
      expect(find.text('Updating this display'), findsNothing,
          reason: 'no full-screen hold');
      expect(find.text('After'), findsOneWidget,
          reason: 'the new content is there at once, fading in');
      // A small pill says so, over the content, then goes.
      expect(find.text('Updating content'), findsOneWidget);
      await tester.pump(const Duration(milliseconds: 500));
      expect(find.text('Before'), findsNothing);
      await tester.pump(const Duration(seconds: 3));
      final pill = tester.widget<AnimatedOpacity>(find.ancestor(
          of: find.text('Updating content'),
          matching: find.byType(AnimatedOpacity)));
      expect(pill.opacity, 0, reason: 'gone after a moment');
      await tester.pumpWidget(const SizedBox());
      await tester.pump(const Duration(seconds: 1));
    });

    testWidgets('a one-video playlist starts its video again at the end',
        (tester) async {
      final (_, pops) = await start(tester, [
        {'item_id': 'i1', 'kind': 'video', 'asset': 'v1', 'duration_ms': 1000},
      ]);
      await pumpVideo(tester);
      expect(platform.sources.map((s) => s.uri), ['file:///cache/v1']);

      // Its duration is no limit: it plays until it ends.
      await tester.pump(const Duration(seconds: 3));
      expect(platform.sources, hasLength(1));

      platform.complete(0);
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 600));
      await pumpVideo(tester);
      expect(platform.sources.map((s) => s.uri),
          ['file:///cache/v1', 'file:///cache/v1']);
      expect(platform.playing, contains(1));

      await tester.pump(const Duration(seconds: 1));
      expect(pops.single['item_id'], 'i1');
      expect(pops.single['outcome'], 'played');
      await tester.pumpWidget(const SizedBox());
      await tester.pump(const Duration(seconds: 1));
    });

    testWidgets('a video that fails is recorded and skipped', (tester) async {
      platform.failOn = 'broken';
      final (_, pops) = await start(tester, [
        {'item_id': 'bad', 'kind': 'video', 'asset': 'v2', 'duration_ms': 1000},
        {
          'item_id': 'text',
          'kind': 'layout',
          'slide': {'title': 'Welcome'},
          'duration_ms': 5000
        },
      ]);
      await tester.pump(const Duration(milliseconds: 600));
      await pumpVideo(tester);
      expect(find.text('Welcome'), findsOneWidget);

      await tester.pump(const Duration(seconds: 1));
      expect(pops.single['item_id'], 'bad');
      expect(pops.single['outcome'], 'error');
      await tester.pumpWidget(const SizedBox());
      await tester.pump(const Duration(seconds: 1));
    });
  });
}
