import 'package:flutter/material.dart';

import '../models/link_status.dart';
import '../widgets/tv_frame.dart';

/// Shown when nothing is playing and the box cannot reach the network or NEXIQ.
class LinkScreen extends StatelessWidget {
  const LinkScreen({super.key, required this.message});

  final String message;

  @override
  Widget build(BuildContext context) {
    final offline = message == noInternet;
    return TvStage(
      swapKey: 'link-${offline ? 'wifi' : 'cloud'}',
      title: message,
      subtitle: linkDetail(message),
      mark: TvSideIcon(offline ? Icons.wifi_off : Icons.cloud_off),
    );
  }
}
