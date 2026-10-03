import 'dart:async';
import 'dart:convert';

import 'package:flutter/foundation.dart';
import 'package:http/http.dart' as http;

import '../models/command.dart';
import '../models/player_state.dart';
import '../models/program.dart';

/// One server-sent event.
class SseEvent {
  const SseEvent(this.name, this.data);
  final String name;
  final String data;
}

/// Parses a text/event-stream body into events (comments and ids ignored).
Stream<SseEvent> parseSse(Stream<List<int>> body) async* {
  var name = 'message';
  final data = <String>[];
  await for (final line in const LineSplitter().bind(utf8.decoder.bind(body))) {
    if (line.isEmpty) {
      if (data.isNotEmpty) yield SseEvent(name, data.join('\n'));
      name = 'message';
      data.clear();
    } else if (line.startsWith(':')) {
      continue;
    } else if (line.startsWith('event:')) {
      name = line.substring(6).trim();
    } else if (line.startsWith('data:')) {
      data.add(line.substring(5).trimLeft());
    }
  }
}

/// nexiqd's player API on localhost. [start] opens the event stream, which
/// keeps [state] and [program] current and reconnects on its own; the rest
/// are the few things the player reports or asks.
class DaemonService {
  DaemonService({
    this.baseUrl = 'http://127.0.0.1:8090',
    http.Client? client,
    this.idleTimeout = const Duration(seconds: 45),
  }) : _client = client ?? http.Client();

  final String baseUrl;
  final http.Client _client;

  /// The daemon sends a keepalive every 15 s; a stream silent for this long
  /// is dead.
  final Duration idleTimeout;

  final ValueNotifier<PlayerState?> state = ValueNotifier(null);
  final ValueNotifier<Program> program = ValueNotifier(Program.none);
  final ValueNotifier<bool> connected = ValueNotifier(false);
  final _commands = StreamController<PlayerCommand>.broadcast();

  /// Commands for the player: identify, refresh, display_power.
  Stream<PlayerCommand> get commands => _commands.stream;

  bool _started = false;
  bool _disposed = false;
  http.Client? _stream;

  /// Opens the event stream (once).
  void start() {
    if (_started || _disposed) return;
    _started = true;
    unawaited(_run());
  }

  Future<void> _run() async {
    var backoff = const Duration(milliseconds: 250);
    while (!_disposed) {
      var delivered = false;
      try {
        delivered = await _listen();
      } catch (_) {
        // Reconnect below.
      }
      if (_disposed) return;
      connected.value = false;
      if (delivered) backoff = const Duration(milliseconds: 250);
      await Future<void>.delayed(backoff);
      backoff *= 2;
      if (backoff > const Duration(seconds: 5)) {
        backoff = const Duration(seconds: 5);
      }
    }
  }

  Future<bool> _listen() async {
    final client = http.Client();
    _stream = client;
    var delivered = false;
    try {
      final req = http.Request('GET', Uri.parse('$baseUrl/v1/player/events'))
        ..headers['Accept'] = 'text/event-stream';
      final resp = await client.send(req).timeout(const Duration(seconds: 5));
      if (resp.statusCode != 200) {
        throw DaemonException('events HTTP ${resp.statusCode}');
      }
      connected.value = true;
      await for (final ev in parseSse(resp.stream.timeout(idleTimeout))) {
        delivered = true;
        _dispatch(ev);
      }
    } finally {
      client.close();
    }
    return delivered;
  }

  void _dispatch(SseEvent ev) {
    final Object? body;
    try {
      body = jsonDecode(ev.data);
    } catch (_) {
      return;
    }
    if (body is! Map) return;
    final json = Map<String, dynamic>.from(body);
    switch (ev.name) {
      case 'state':
        state.value = PlayerState.fromJson(json);
      case 'program':
        program.value = Program.fromJson(json);
      case 'command':
        final cmd = PlayerCommand.fromJson(json);
        if (cmd.name == 'identify') {
          final secs = (cmd.args['seconds'] as num?)?.toInt() ?? 30;
          final cur = state.value;
          if (cur != null) {
            state.value = cur.copyWith(
              identifyUntil: DateTime.now().add(Duration(seconds: secs)),
            );
          }
        }
        _commands.add(cmd);
    }
  }

  /// The first state the daemon sends, or null if none comes in [timeout].
  Future<PlayerState?> firstState(Duration timeout) async {
    if (state.value != null) return state.value;
    final done = Completer<PlayerState?>();
    void listener() {
      if (state.value != null && !done.isCompleted) done.complete(state.value);
    }

    state.addListener(listener);
    final timer = Timer(timeout, () {
      if (!done.isCompleted) done.complete(null);
    });
    try {
      return await done.future;
    } finally {
      timer.cancel();
      state.removeListener(listener);
    }
  }

  Future<void> _post(String path, Object? body,
      {Set<int> ok = const {200, 204}}) async {
    final response = await _client
        .post(
          Uri.parse('$baseUrl$path'),
          headers: {'Content-Type': 'application/json'},
          body: body == null ? null : jsonEncode(body),
        )
        .timeout(const Duration(seconds: 5));
    if (!ok.contains(response.statusCode)) {
      throw DaemonException('$path HTTP ${response.statusCode}');
    }
  }

  Future<void> postSetup({
    String? region,
    String? language,
    String? name,
    bool? done,
  }) {
    return _post('/v1/player/setup', {
      if (region != null) 'region': region,
      if (language != null) 'language': language,
      if (name != null) 'name': name,
      if (done != null) 'done': done,
    });
  }

  Future<void> postPower(String action) =>
      _post('/v1/player/power', {'action': action});

  /// Blanks the picture or brings it back. The phone's remote uses the
  /// cloud command; this is the same switch from the TV itself.
  Future<void> postDisplay(bool on) =>
      _post('/v1/player/display', {'on': on});

  /// Records Download or Later. The box starts the download itself.
  Future<void> postOta({required bool download}) =>
      _post('/v1/player/ota', {'download': download});

  /// Reports plays for proof of play.
  Future<void> postPop(List<PlayRecord> plays) {
    if (plays.isEmpty) return Future.value();
    return _post('/v1/player/pop', {
      'events': [for (final p in plays) p.toJson()],
    });
  }

  /// Tells the daemon content is on screen (the OS's health gate waits
  /// for it after an update).
  Future<void> postFrame() => _post('/v1/player/frame', null);

  /// Raises the setup network again, to move the screen to another Wi-Fi.
  Future<void> postNetworkSetup() => _post('/v1/player/network-setup', null);

  void dispose() {
    _disposed = true;
    _stream?.close();
    _client.close();
    _commands.close();
  }
}

class DaemonException implements Exception {
  DaemonException(this.message);
  final String message;

  @override
  String toString() => 'DaemonException: $message';
}
