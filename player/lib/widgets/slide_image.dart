import 'dart:io';

import 'package:flutter/widgets.dart';

import '../models/playlist.dart';

/// The picture an image slide shows: the cached file when nexiqd has it (the
/// player runs on the same box), else the daemon's URL; decoded no wider than
/// the screen, so a large photo costs a Pi 3 a 1080p decode and upload, not a
/// full-size one. The same item gives an equal provider, so preloading the
/// next slide fills the cache the slide then reads. Null for a slide with no
/// picture (text, or a video).
ImageProvider? slideImage(PlaylistItem item, {required int width}) {
  if (item.isVideo) return null;
  final path = item.path;
  final url = item.url;
  final ImageProvider base;
  if (path != null && path.isNotEmpty) {
    base = FileImage(File(path));
  } else if (url != null && url.isNotEmpty) {
    base = NetworkImage(url);
  } else {
    return null;
  }
  return ResizeImage(base, width: width, allowUpscaling: false);
}

/// The screen's width in device pixels: what [slideImage] decodes to.
int screenPixelWidth(BuildContext context) {
  final m = MediaQuery.of(context);
  final px = (m.size.width * m.devicePixelRatio).round();
  return px > 0 ? px : 1920;
}
