/// What the box can say about its link to the network and to NEXIQ.
///
/// The player never calls the cloud itself. nexiqd already holds the
/// production socket; these strings are that socket, plus Wi-Fi, in one line.
const noInternet = 'No internet';
const cloudUnreachable = "Can't reach NEXIQ";
const boxUnreachable = "Can't reach this Nexiq Box";

String? linkMessage({
  required bool daemonDown,
  required bool wifi,
  required bool cloud,
}) {
  if (daemonDown) return boxUnreachable;
  if (!wifi) return noInternet;
  if (!cloud) return cloudUnreachable;
  return null;
}

String linkDetail(String message) {
  switch (message) {
    case noInternet:
      return 'Connect this display from the NEXIQ app. It will continue on its own.';
    case cloudUnreachable:
      return 'The network is up. This display will keep trying.';
    default:
      return 'The player will try again in a moment.';
  }
}

/// Holds a link message back until the box has been offline for [grace]:
/// every start spends a few seconds before Wi-Fi and the cloud are up, and a
/// Wi-Fi blip passes, neither worth "No internet" on the TV. The clock runs
/// from the first message and keeps running while the message changes (no
/// Wi-Fi, then the cloud not yet); coming back online resets it.
class LinkGrace {
  LinkGrace({this.grace = const Duration(seconds: 30)});

  final Duration grace;
  DateTime? _since;

  /// The message to show now, or null while it's held back (or online).
  String? shown(String? message, DateTime now) {
    if (message == null) {
      _since = null;
      return null;
    }
    _since ??= now;
    return now.difference(_since!) >= grace ? message : null;
  }

  /// How long until a held-back message shows; null when none is waiting.
  Duration? untilShown(DateTime now) {
    final since = _since;
    if (since == null) return null;
    final left = grace - now.difference(since);
    return left > Duration.zero ? left : null;
  }
}
