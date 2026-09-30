import 'package:flutter/material.dart';

import '../widgets/splash_widget.dart';

class SplashScreen extends StatelessWidget {
  const SplashScreen({
    super.key,
    this.complete = false,
    this.onFinished,
    required this.startFill,
  });

  /// See [SplashWidget.complete].
  final bool complete;
  final VoidCallback? onFinished;
  final double startFill;

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      backgroundColor: Colors.black,
      body: SplashWidget(
        complete: complete,
        onFinished: onFinished,
        startFill: startFill,
      ),
    );
  }
}
