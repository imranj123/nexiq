import 'package:flutter/services.dart';

/// One press from the phone remote, turned into the same key a keyboard sends.
/// Home and settings are handled by the screen itself; they are not keys.
void pressRemoteKey(String name) {
  final (LogicalKeyboardKey, PhysicalKeyboardKey)? keys = switch (name) {
    'up' => (LogicalKeyboardKey.arrowUp, PhysicalKeyboardKey.arrowUp),
    'down' => (LogicalKeyboardKey.arrowDown, PhysicalKeyboardKey.arrowDown),
    'left' => (LogicalKeyboardKey.arrowLeft, PhysicalKeyboardKey.arrowLeft),
    'right' => (LogicalKeyboardKey.arrowRight, PhysicalKeyboardKey.arrowRight),
    'ok' => (LogicalKeyboardKey.enter, PhysicalKeyboardKey.enter),
    'back' => (LogicalKeyboardKey.escape, PhysicalKeyboardKey.escape),
    _ => null,
  };
  if (keys == null) return;
  final stamp = Duration(microseconds: DateTime.now().microsecondsSinceEpoch);
  HardwareKeyboard.instance.handleKeyEvent(KeyDownEvent(
    physicalKey: keys.$2,
    logicalKey: keys.$1,
    timeStamp: stamp,
  ));
  HardwareKeyboard.instance.handleKeyEvent(KeyUpEvent(
    physicalKey: keys.$2,
    logicalKey: keys.$1,
    timeStamp: stamp,
  ));
}
