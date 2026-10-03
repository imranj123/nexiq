import 'dart:async';
import 'dart:convert';
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';
import 'package:nexiq_player/models/command.dart';
import 'package:nexiq_player/services/daemon.dart';

/// A fake nexiqd: an SSE stream the test writes to, and a record of posts.
class FakeDaemon {
  late HttpServer server;
  final streams = StreamController<HttpResponse>.broadcast();
  final posts = <String, List<Object?>>{};
  int connects = 0;

  String get url => 'http://127.0.0.1:${server.port}';

  Future<void> start() async {
    server = await HttpServer.bind(InternetAddress.loopbackIPv4, 0);
    server.listen((req) async {
      if (req.method == 'GET' && req.uri.path == '/v1/player/events') {
        connects++;
        req.response.headers.contentType =
            ContentType('text', 'event-stream', charset: 'utf-8');
        req.response.bufferOutput = false;
        streams.add(req.response);
        return;
      }
      final body = await utf8.decoder.bind(req).join();
      posts
          .putIfAbsent(req.uri.path, () => [])
          .add(body.isEmpty ? null : jsonDecode(body));
      req.response.statusCode = req.uri.path == '/v1/player/frame' ? 204 : 200;
      req.response.write('{"ok":true}');
      await req.response.close();
    });
  }

  static void send(HttpResponse r, String event, Object data) {
    r.write('event: $event\ndata: ${jsonEncode(data)}\n\n');
  }
}

Future<void> until(bool Function() cond) async {
  for (var i = 0; i < 200 && !cond(); i++) {
    await Future<void>.delayed(const Duration(milliseconds: 20));
  }
  expect(cond(), isTrue);
}

void main() {
  test('parses events, comments and multi-line data', () async {
    final body = Stream.value(utf8.encode(
        ': keepalive\n\nevent: state\ndata: {"a":\ndata: 1}\n\nevent: x\n\ndata: plain\n\n'));
    final events = await parseSse(body).toList();
    expect(events.map((e) => e.name), ['state', 'message']);
    expect(events.first.data, '{"a":\n1}');
    expect(events.last.data, 'plain');
  });

  test('follows the stream, reconnects, and posts', () async {
    final fake = FakeDaemon();
    await fake.start();
    addTearDown(() => fake.server.close(force: true));
    final responses = <HttpResponse>[];
    fake.streams.stream.listen(responses.add);

    final daemon = DaemonService(baseUrl: fake.url);
    addTearDown(daemon.dispose);
    final commands = <PlayerCommand>[];
    daemon.commands.listen(commands.add);
    daemon.start();

    await until(() => responses.length == 1);
    final first = responses.first;
    FakeDaemon.send(first, 'state', {
      'device_id': 'dev',
      'name': 'Lobby',
      'claimed': false,
      'cloud_online': true,
      'network_ssid': 'Venue',
      'pairing': {
        'code': 'ABCD-EFGH',
        'claim_url': 'https://app.nexiq.app/claim?c=tok',
        'expires_at': '2030-01-01T00:00:00Z',
      },
      'setup': {
        'ssid': 'NEXIQ-ABCD',
        'psk': 'PSK',
        'pin': '123456',
        'url': 'nexiq://setup'
      },
    });
    FakeDaemon.send(first, 'program', {
      'manifest_version': 3,
      'target': {'kind': 'playlist', 'ref': 'pl'},
      'playlists': {
        'pl': {
          'name': 'Menu',
          'items': [
            {
              'item_id': 'i1',
              'kind': 'image',
              'asset': 'a1',
              'duration_ms': 5000
            },
          ],
        },
      },
      'layouts': {},
      'widgets': {},
      'assets': {
        'a1': {
          'kind': 'image',
          'url': 'http://127.0.0.1:8090/v1/player/assets/a1',
          'cached': true
        },
      },
    });
    FakeDaemon.send(first, 'command', {
      'name': 'identify',
      'args': {'seconds': 30}
    });
    first.write(': keepalive\n\n');

    final state = await daemon.firstState(const Duration(seconds: 5));
    expect(state?.name, 'Lobby');
    expect(state?.pairingCode, 'ABCD-EFGH');
    expect(state?.setup?.pin, '123456');
    expect(state?.wifiConnected, isTrue);
    await until(() => daemon.program.value.manifestVersion == 3);
    expect(
        daemon.program.value.slides().single.item.url, contains('/assets/a1'));
    await until(() => commands.isNotEmpty);
    expect(commands.single.name, 'identify');
    expect(commands.single.args['seconds'], 30);
    expect(daemon.state.value?.identifyUntil, isNotNull);
    expect(daemon.state.value!.identifyUntil!.isAfter(DateTime.now()), isTrue);
    expect(daemon.connected.value, isTrue);

    // The daemon restarts: the player comes back on its own.
    await first.close();
    await until(() => responses.length == 2);
    FakeDaemon.send(
        responses[1], 'state', {'device_id': 'dev', 'name': 'Renamed'});
    await until(() => daemon.state.value?.name == 'Renamed');

    await daemon.postPop([
      PlayRecord(
          startedAt: DateTime.utc(2026, 9, 26, 12),
          durationMs: 5000,
          playlistId: 'pl',
          itemId: 'i1',
          assetId: 'a1'),
    ]);
    await daemon.postFrame();
    await daemon.postNetworkSetup();
    await daemon.postSetup(region: 'US', done: true);
    final pop = fake.posts['/v1/player/pop']!.single as Map;
    expect((pop['events'] as List).single, {
      'started_at': '2026-09-26T12:00:00.000Z',
      'duration_ms': 5000,
      'outcome': 'played',
      'playlist_id': 'pl',
      'item_id': 'i1',
      'asset_id': 'a1',
    });
    expect(fake.posts['/v1/player/frame'], hasLength(1));
    expect(fake.posts['/v1/player/network-setup'], hasLength(1));
    expect(
        fake.posts['/v1/player/setup']!.single, {'region': 'US', 'done': true});
  });

  test('first state gives up when the daemon never answers', () async {
    final daemon = DaemonService(baseUrl: 'http://127.0.0.1:9');
    addTearDown(daemon.dispose);
    expect(await daemon.firstState(const Duration(milliseconds: 50)), isNull);
    expect(() => daemon.postFrame(), throwsA(anything));
  });
}
