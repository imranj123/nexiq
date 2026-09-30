/// Which setup path the operator picked on the first screen. [ble] is the
/// default when the box has Bluetooth: a phone nearby does the rest.
enum SetupPath { unset, ble, device, manual }

enum SetupStep {
  nearby,
  chooser,
  region,
  language,
  pair,
  wifi,
  update,
  name,
  signIn,
  welcome,
}

/// Steps for the current path.
///
/// Setup opens on the Nexiq Box choice. Device setup skips region and language
/// and opens on the pairing code. Manual setup walks the full wizard. Both
/// check for an update after Wi-Fi, then continue through name, sign-in, and
/// welcome.
List<SetupStep> setupSteps(SetupPath path) {
  switch (path) {
    case SetupPath.unset:
      return const [SetupStep.chooser];
    case SetupPath.ble:
      // Bring a phone close: the phone names the screen and adds it to the
      // organization, so the TV only follows along.
      return const [SetupStep.nearby];
    case SetupPath.device:
      return const [
        SetupStep.chooser,
        SetupStep.pair,
        SetupStep.wifi,
        SetupStep.update,
        SetupStep.name,
        SetupStep.signIn,
        SetupStep.welcome,
      ];
    case SetupPath.manual:
      return const [
        SetupStep.chooser,
        SetupStep.region,
        SetupStep.language,
        SetupStep.pair,
        SetupStep.wifi,
        SetupStep.update,
        SetupStep.name,
        SetupStep.signIn,
        SetupStep.welcome,
      ];
  }
}

/// One step forward or back. The update step is skipped when the box has no offer.
int stepIndex(List<SetupStep> steps, int from, int direction,
    {required bool offer}) {
  var dest = from + direction;
  if (dest >= 0 &&
      dest < steps.length &&
      steps[dest] == SetupStep.update &&
      !offer) {
    dest += direction;
  }
  if (dest < 0) return 0;
  if (dest >= steps.length) return steps.length - 1;
  return dest;
}
