import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';
import 'package:nexiq_player/models/ota_state.dart';
import 'package:nexiq_player/models/player_state.dart';
import 'package:nexiq_player/models/program.dart';
import 'package:nexiq_player/screens/player_screen.dart';
import 'package:nexiq_player/services/daemon.dart';

Map<String, dynamic> _program({String? path}) => {
      'manifest_version': 1,
      'target': {'kind': 'playlist', 'ref': 'pl'},
      'playlists': {
        'pl': {
          'name': 'Loop',
          'items': [
            {
              'item_id': 'a',
              'kind': 'layout',
              'slide': {'title': 'Welcome'},
              'duration_ms': 60000
            },
            {'item_id': 'v', 'kind': 'video', 'asset': 'v1'},
          ],
        },
      },
      'assets': {
        'v1': {
          'kind': 'video',
          'url': 'http://127.0.0.1:8090/v1/player/assets/v1',
          if (path != null) 'path': path,
        },
      },
    };

void main() {
  test('a video arriving on disk changes what the screen plays', () {
    final before = Program.fromJson(_program()).signature;
    final after = Program.fromJson(_program(path: '/cache/v1')).signature;
    expect(after, isNot(before));
  });

  test('the download is said over content, then the install takes over', () {
    const down = OtaStatus(phase: 'downloading', progress: 0.42);
    expect(otaDownloadShown(down), isTrue);
    expect(otaDownloadLabel(down), 'Downloading update · 42%');
    expect(otaDownloadLabel(const OtaStatus(phase: 'downloading')),
        'Downloading update');
    expect(otaDownloadLabel(const OtaStatus(phase: 'verifying')),
        'Checking update');
    expect(otaDownloadShown(const OtaStatus(phase: 'offered')), isFalse);
    expect(otaDownloadShown(const OtaStatus(phase: 'installing')), isFalse);
  });

  testWidgets('content keeps playing under a download pill', (tester) async {
    final daemon = DaemonService(
      client: MockClient((_) async => http.Response('', 204)),
    );
    daemon.state.value = PlayerState.fromJson(const {
      'cloud_online': true,
      'ota': {'phase': 'downloading', 'version': '0.0.23', 'progress': 0.5},
    });
    daemon.program.value = Program.fromJson(_program(path: '/cache/v1'));
    await tester.pumpWidget(MaterialApp(home: PlayerScreen(daemon: daemon)));
    await tester.pump(const Duration(milliseconds: 900));

    expect(find.text('Welcome'), findsOneWidget);
    expect(find.text('Downloading update · 50%'), findsOneWidget);
    expect(find.text('Downloading Update'), findsNothing,
        reason: 'the full update screen waits for the install');

    await tester.pumpWidget(const SizedBox());
    await tester.pump(const Duration(seconds: 1));
  });
}
