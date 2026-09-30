/// No filesystem on the web: there is never a hand-off.
String? readHandoffFile(String path) => null;

/// No boot screen on the web.
Future<void> endBootSplash({String tool = ''}) async {}
