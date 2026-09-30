import 'package:flutter_test/flutter_test.dart';
import 'package:nexiq_player/models/program.dart';

Map<String, dynamic> program(Map<String, dynamic> target) => {
      'manifest_version': 2,
      'target': target,
      'playlists': {
        'pl': {
          'name': 'Menu',
          'items': [
            {
              'item_id': 'i1',
              'kind': 'image',
              'asset': 'a1',
              'duration_ms': 8000
            },
            {
              'item_id': 'i2',
              'kind': 'layout',
              'slide': {'title': 'Hi'},
              'duration_ms': 200
            },
          ],
        },
      },
      'layouts': {
        'ly': {
          'name': 'Board',
          'template': 'split',
          'zones': [
            {
              'id': 'z1',
              'x': 0,
              'y': 0,
              'w': 50,
              'h': 100,
              'z': 1,
              'content': {'kind': 'widget', 'ref': 'w'}
            },
            {
              'id': 'z2',
              'x': 50,
              'y': 0,
              'w': 50,
              'h': 50,
              'content': {'kind': 'media', 'ref': 'a1'}
            },
            {
              'id': 'z3',
              'x': 50,
              'y': 50,
              'w': 50,
              'h': 50,
              'content': {'kind': 'playlist', 'ref': 'pl'}
            },
            {
              'id': 'z4',
              'x': 0,
              'y': 0,
              'w': 1,
              'h': 1,
              'content': {'kind': 'none'}
            },
          ],
        },
      },
      'widgets': {
        'w': {'name': 'Clock', 'type': 'clock', 'config': {}},
      },
      'assets': {
        'a1': {
          'kind': 'image',
          'name': 'a.png',
          'url': 'http://127.0.0.1:8090/v1/player/assets/a1'
        },
      },
    };

void main() {
  test('a playlist becomes its slides', () {
    final p = Program.fromJson(program({'kind': 'playlist', 'ref': 'pl'}));
    final slides = p.slides();
    expect(slides, hasLength(2));
    expect(slides[0].item.url, endsWith('/assets/a1'));
    expect(slides[0].durationMs, 8000);
    expect(slides[0].assetId, 'a1');
    expect(slides[0].playlistId, 'pl');
    expect(slides[1].item.kind, 'layout');
    expect(slides[1].item.title, 'Hi');
    expect(slides[1].durationMs, 1000,
        reason: 'a slide shows for at least a second');
  });

  test('a layout becomes one slide with its zones filled in', () {
    final p = Program.fromJson(program({'kind': 'layout', 'ref': 'ly'}));
    final slide = p.slides().single;
    expect(slide.layoutId, 'ly');
    final zones = slide.item.layout!['zones'] as List;
    expect(zones, hasLength(4));
    expect((zones[0] as Map)['widget'], containsPair('type', 'clock'));
    expect((zones[0] as Map)['z_index'], 1);
    expect((zones[1] as Map)['media'], containsPair('kind', 'image'));
    expect(((zones[2] as Map)['playlist'] as Map)['items'], hasLength(1));
    expect(slide.item.layout!['title'], 'Board');
  });

  test('nothing, or a target that is missing, plays nothing', () {
    expect(Program.none.slides(), isEmpty);
    expect(
        Program.fromJson(program({'kind': 'playlist', 'ref': 'gone'})).slides(),
        isEmpty);
    expect(
        Program.fromJson(program({'kind': 'layout', 'ref': 'gone'})).slides(),
        isEmpty);
    expect(Program.fromJson(const {}).kind, 'none');
  });

  test('the signature follows what is on screen', () {
    final a = Program.fromJson(program({'kind': 'playlist', 'ref': 'pl'}));
    final b = Program.fromJson({
      ...program({'kind': 'playlist', 'ref': 'pl'}),
      'manifest_version': 9
    });
    final c = Program.fromJson(program({'kind': 'layout', 'ref': 'ly'}));
    expect(a.signature, b.signature,
        reason: 'a new version with the same content changes nothing');
    expect(a.signature, isNot(c.signature));
  });
}
