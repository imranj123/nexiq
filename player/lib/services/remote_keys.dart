import 'package:flutter/services.dart';

/// A screen that can take a remote press itself (the settings list). The last
/// one to register is the one on top.
typedef RemoteKeyHandler = void Function(String name);

final List<RemoteKeyHandler> _remoteHandlers = [];

void registerRemoteKeys(RemoteKeyHandler handler) {
  _remoteHandlers.add(handler);
}

void unregisterRemoteKeys(RemoteKeyHandler handler) {
  _remoteHandlers.remove(handler);
}

/// One press from the phone remote. The list on screen takes it directly.
/// Home and settings are handled by the screen itself; they are not keys.
/// A keyboard event is only the fallback, for a screen with no list.
void pressRemoteKey(String name) {
  if (_remoteHandlers.isNotEmpty) {
    _remoteHandlers.last(name);
    return;
  }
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
