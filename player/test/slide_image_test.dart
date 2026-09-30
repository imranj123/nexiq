import 'dart:io';

import 'package:flutter/painting.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nexiq_player/models/playlist.dart';
import 'package:nexiq_player/widgets/slide_image.dart';

// An image playlist flickered on its first round on a Pi 3: each image was
// fetched over HTTP and decoded full size only when its crossfade began.
void main() {
  test('the cached file, decoded no wider than the screen', () {
    final p = slideImage(
      const PlaylistItem(
          durationSec: 10,
          kind: 'image',
          url: 'http://127.0.0.1:8090/v1/player/assets/a',
          path: '/cache/a'),
      width: 1920,
    )!;
    expect(p, isA<ResizeImage>());
    final r = p as ResizeImage;
    expect(r.width, 1920);
    expect(r.allowUpscaling, isFalse);
    expect(r.imageProvider, isA<FileImage>());
    expect((r.imageProvider as FileImage).file.path, File('/cache/a').path);
  });

  test("the daemon's URL when it isn't cached, and nothing for a text slide",
      () {
    final p = slideImage(
      const PlaylistItem(
          durationSec: 10,
          kind: 'image',
          url: 'http://127.0.0.1:8090/v1/player/assets/a'),
      width: 1920,
    ) as ResizeImage;
    expect(p.imageProvider, isA<NetworkImage>());
    expect(
        slideImage(const PlaylistItem(durationSec: 10, kind: 'layout'),
            width: 1920),
        isNull);
  });

  test(
      'the same item gives the same cache key, so a preload is what the slide shows',
      () async {
    const item = PlaylistItem(durationSec: 10, kind: 'image', path: '/cache/a');
    final a = await slideImage(item, width: 1920)!
        .obtainKey(ImageConfiguration.empty);
    final b = await slideImage(item, width: 1920)!
        .obtainKey(ImageConfiguration.empty);
    expect(a, b);
  });
}
