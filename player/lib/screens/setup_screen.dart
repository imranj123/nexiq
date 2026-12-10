import 'dart:async';
import 'package:flutter/foundation.dart';
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';

import '../models/link_status.dart';
import '../models/ota_state.dart';
import '../models/player_state.dart';
import '../services/daemon.dart';
import '../services/remote_keys.dart';
import '../models/command.dart';
import 'settings_screen.dart';
import '../setup/setup_flow.dart';
import '../theme/tv.dart';
import '../widgets/nearby_mark.dart';
import '../widgets/pairing_panel.dart';
import '../widgets/qr_mark.dart';
import '../widgets/setup_status.dart';
import '../widgets/tv_frame.dart';
import 'ota_screen.dart';

typedef SetupCompleteCallback = void Function();

class SetupScreen extends StatefulWidget {
  const SetupScreen({
    super.key,
    required this.daemon,
    required this.initialState,
    required this.onComplete,
    this.previewOta,
    this.animate = true,
  });

  final DaemonService daemon;
  final PlayerState initialState;
  final SetupCompleteCallback onComplete;

  /// Web preview offer. The OS image uses only [PlayerState.ota] from nexiqd.
  final OtaStatus? previewOta;

  /// Off in tests: the nearby animation never settles.
  final bool animate;

  @override
  State<SetupScreen> createState() => _SetupScreenState();
}

class _SetupScreenState extends State<SetupScreen> {
  static const _regions = [
    ('GB', 'United Kingdom'),
    ('US', 'United States'),
    ('CA', 'Canada'),
    ('AU', 'Australia'),
    ('DE', 'Germany'),
    ('FR', 'France'),
    ('ES', 'Spain'),
    ('IT', 'Italy'),
    ('NL', 'Netherlands'),
    ('IE', 'Ireland'),
    ('IN', 'India'),
    ('AE', 'United Arab Emirates'),
    ('SG', 'Singapore'),
    ('JP', 'Japan'),
  ];

  static const _languages = [
    ('en-GB', 'English (United Kingdom)'),
    ('en-US', 'English (United States)'),
    ('en-AU', 'English (Australia)'),
    ('de-DE', 'Deutsch'),
    ('fr-FR', 'Français'),
    ('es-ES', 'Español'),
    ('it-IT', 'Italiano'),
    ('nl-NL', 'Nederlands'),
    ('ja-JP', '日本語'),
  ];

  SetupPath _path = SetupPath.unset;
  int _index = 0;
  bool _forward = true;
  late String _region;
  late String _language;
  late String _displayName;
  late PlayerState _state;
  bool _daemonDown = false;

  /// Someone chose "Set up another way": don't bring the nearby screen back.
  bool _otherWay = false;
  bool _finishing = false;
  bool _settings = false;
  StreamSubscription<PlayerCommand>? _commands;
  final _nameController = TextEditingController();
  final _nameFocus = FocusNode();

  bool get _updateOffered => _state.ota?.phase == 'offered';

  @override
  void initState() {
    super.initState();
    _commands = widget.daemon.commands.listen((command) {
      if (command.name != 'key') return;
      final key = '${command.args['key']}';
      if (key == 'settings') {
        setState(() => _settings = true);
      } else if (key == 'home') {
        _home();
      } else {
        pressRemoteKey(key);
      }
    });
    _state = _keepPreview(widget.initialState);
    _region = _state.region.isNotEmpty ? _state.region : 'GB';
    _language = _state.language.isNotEmpty ? _state.language : 'en-GB';
    _displayName = _state.name.isNotEmpty ? _state.name : 'NEXIQ Display';
    _nameController.text = _displayName;
    if (_state.ble != null) _path = SetupPath.ble;
    _nameController.addListener(() {
      if (mounted) setState(() {});
    });
    widget.daemon.state.addListener(_refreshState);
    widget.daemon.connected.addListener(_refreshState);
  }

  @override
  void dispose() {
    widget.daemon.state.removeListener(_refreshState);
    widget.daemon.connected.removeListener(_refreshState);
    _commands?.cancel();
    _nameController.dispose();
    _nameFocus.dispose();
    super.dispose();
  }

  void _home() {
    if (_finishing) return;
    setState(() {
      _settings = false;
      _otherWay = true;
      _path = SetupPath.unset;
      _index = 0;
    });
  }

  List<SetupStep> get _steps => setupSteps(_path);
  SetupStep get _step => _steps[_index];

  void _refreshState() {
    if (!mounted) return;
    final next = widget.daemon.state.value;
    setState(() {
      _daemonDown = !widget.daemon.connected.value && !kIsWeb;
      if (next != null) _state = _keepPreview(next);
      // Bluetooth may come up after setup opened (the daemon's first state).
      if (_path == SetupPath.unset && !_otherWay && _state.ble != null) {
        _path = SetupPath.ble;
        _index = 0;
      }
    });
    _finishIfClaimedNearby();
  }

  Future<bool> _saveSetup({
    String? region,
    String? language,
    String? name,
    bool? done,
  }) async {
    try {
      await widget.daemon.postSetup(
        region: region,
        language: language,
        name: name,
        done: done,
      );
      if (mounted) setState(() => _daemonDown = false);
      return true;
    } catch (_) {
      if (mounted) setState(() => _daemonDown = true);
      return false;
    }
  }

  String get _languageLabel {
    final code = _language.replaceAll('_', '-');
    for (final language in _languages) {
      if (language.$1 == code) return language.$2;
    }
    return _language;
  }

  PlayerState _keepPreview(PlayerState next) {
    final preview = widget.previewOta;
    if (preview == null || next.ota != null) return next;
    return next.copyWith(ota: preview);
  }

  void _go(int next) {
    final direction = next >= _index ? 1 : -1;
    final dest = stepIndex(_steps, _index, direction, offer: _updateOffered);
    if (dest == _index) return;
    setState(() {
      _forward = dest > _index;
      _index = dest;
    });
  }

  /// The phone did everything: once the screen is claimed, setup is over.
  void _finishIfClaimedNearby() {
    if (_path != SetupPath.ble || !_state.claimed || _finishing) return;
    _finishing = true;
    Future.delayed(const Duration(seconds: 2), () {
      if (mounted) _finishSetup();
    });
  }

  void _otherWayChosen() {
    setState(() {
      _otherWay = true;
      _path = SetupPath.unset;
      _index = 0;
      _forward = true;
    });
  }

  void _backToNearby() {
    setState(() {
      _otherWay = false;
      _path = SetupPath.ble;
      _index = 0;
      _forward = false;
    });
  }

  void _choose(SetupPath path) {
    if (path == SetupPath.device && _state.setup == null) {
      // With Bluetooth the setup network waits until someone asks for it.
      widget.daemon.postNetworkSetup().catchError((_) {});
    }
    setState(() {
      _path = path;
      _forward = true;
      final steps = setupSteps(path);
      final target =
          path == SetupPath.device ? SetupStep.pair : SetupStep.region;
      _index = steps.indexOf(target);
    });
  }

  void _back() {
    if (_index == 0) return;
    final dest = stepIndex(_steps, _index, -1, offer: _updateOffered);
    setState(() {
      _forward = false;
      _index = dest;
      if (_steps[dest] == SetupStep.chooser) {
        _path = SetupPath.unset;
      }
    });
  }

  void _continueFromWifi() {
    _refreshState();
    _go(_index + 1);
  }

  Future<void> _chooseUpdate(bool download) async {
    try {
      await widget.daemon.postOta(download: download);
    } catch (_) {
      // Setup still continues if the player API is briefly down.
    }
    if (!mounted) return;
    _go(_index + 1);
  }

  Future<void> _pickRegion(String code) async {
    setState(() => _region = code);
    if (!await _saveSetup(region: code) || !mounted) return;
    _go(_index + 1);
  }

  Future<void> _pickLanguage(String code) async {
    setState(() => _language = code);
    if (!await _saveSetup(language: code) || !mounted) return;
    _go(_index + 1);
  }

  Future<void> _saveName() async {
    final name = _nameController.text.trim();
    if (name.isEmpty) return;
    _displayName = name;
    if (!await _saveSetup(name: name) || !mounted) return;
    _go(_index + 1);
  }

  Future<void> _finishSetup() async {
    if (!await _saveSetup(done: true) || !mounted) return;
    widget.onComplete();
  }

  @override
  Widget build(BuildContext context) {
    return Focus(
      autofocus: true,
      onKeyEvent: (_, event) {
        if (event is! KeyDownEvent) return KeyEventResult.ignored;
        if (event.logicalKey == LogicalKeyboardKey.settings) {
          setState(() => _settings = true);
          return KeyEventResult.handled;
        }
        if (event.logicalKey == LogicalKeyboardKey.goHome) {
          _home();
          return KeyEventResult.handled;
        }
        return KeyEventResult.ignored;
      },
      child: _settings
          ? SettingsScreen(
              daemon: widget.daemon,
              state: _state,
              onClose: () => setState(() => _settings = false))
          : _screen(),
    );
  }

  Widget _screen() {
    if (otaTakesOver(_state.ota, screenBusy: true)) {
      return OtaScreen(ota: _state.ota!);
    }
    return Stack(
      fit: StackFit.expand,
      children: [
        _frame(),
        Positioned(
          top: 28,
          right: 36,
          child: SetupStatus(
            wifi: _state.wifiConnected,
            language: _languageLabel,
            error: linkMessage(
              daemonDown: _daemonDown,
              wifi: _state.wifiConnected,
              cloud: _state.cloudOnline,
            ),
          ),
        ),
      ],
    );
  }

  Widget _frame() {
    switch (_step) {
      case SetupStep.nearby:
        return _nearbyStep();
      case SetupStep.chooser:
        return _chooser();
      case SetupStep.region:
        return _regionStep();
      case SetupStep.language:
        return _languageStep();
      case SetupStep.pair:
        return _pairStep();
      case SetupStep.wifi:
        return _wifiStep();
      case SetupStep.update:
        return _updateStep();
      case SetupStep.name:
        return _nameStep();
      case SetupStep.signIn:
        return _signInStep();
      case SetupStep.welcome:
        return _welcomeStep();
    }
  }

  Widget _chooser() {
    return TvStage(
      swapKey: 'chooser',
      forward: _forward,
      title: 'Set Up Your Nexiq Box',
      subtitle:
          'Use your Mobile device to automatically add your credentials and Wi-Fi settings to this Nexiq Box.',
      footnote:
          'Requires iOS 9.1 / Android 12 or later.\nNot available on Tablets.',
      onBack: _state.ble != null ? _backToNearby : null,
      choices: [
        TvChoice(
            label: 'Set Up with Device',
            onActivate: () => _choose(SetupPath.device)),
        TvChoice(
            label: 'Set Up Manually',
            onActivate: () => _choose(SetupPath.manual)),
      ],
    );
  }

  /// The name a phone sees: NEXIQ- and the end of the id, as the setup
  /// network's SSID.
  String get _nearbyName {
    final id = _state.deviceId;
    if (id.isEmpty) return 'NEXIQ';
    return 'NEXIQ-${id.substring(id.length < 4 ? 0 : id.length - 4).toUpperCase()}';
  }

  Widget _nearbyStep() {
    final ble = _state.ble;
    final phase = ble?.phase ?? 'advertising';
    final phone = (ble?.phone ?? '').isEmpty ? 'your phone' : ble!.phone;
    final linked = _state.claimed ||
        const {'connected', 'confirm', 'authorized'}.contains(phase);
    final (title, subtitle) = switch (phase) {
      _ when _state.claimed => (
          'All Set',
          _state.org.isEmpty
              ? 'This display is ready.'
              : 'This display is now part of ${_state.org}.',
        ),
      'connected' => ('Connecting…', 'A phone is connecting to this display.'),
      'confirm' => (
          'Does $phone Show This Code?',
          'Check that the code on your phone matches, then confirm it there.',
        ),
      'authorized' => _state.wifiConnected
          ? ('Adding This Display…', 'Connected to ${_state.wifiSsid}.')
          : ('Setting Up with $phone', 'Choose a Wi-Fi network on your phone.'),
      'locked' => (
          'Try Again in a Few Minutes',
          'Too many codes didn\'t match. You can also set up another way.',
        ),
      _ => (
          'Bring Your Phone Close',
          'Open the NEXIQ app on your phone and hold it near this display.',
        ),
    };
    return TvStage(
      swapKey: 'nearby-$phase-${_state.claimed}',
      forward: _forward,
      title: title,
      subtitle: subtitle,
      // Looping while it waits. Once a phone is connected it stays docked,
      // and the ripples and glow go on: a still mark read as a hung player.
      mark: NearbyMark(
        animate: widget.animate,
        linked: linked,
      ),
      status: phase == 'confirm'
          ? Text(
              ble!.code,
              key: const Key('ble-code'),
              style: const TextStyle(
                fontSize: 96,
                fontWeight: FontWeight.w600,
                letterSpacing: 18,
                fontFeatures: [FontFeature.tabularFigures()],
                color: TvColors.ink,
              ),
            )
          : Text(
              _nearbyName,
              style: const TextStyle(
                fontSize: 22,
                letterSpacing: 2,
                color: TvColors.muted,
              ),
            ),
      choices: [
        if (!_state.claimed)
          TvChoice(label: 'Set Up Another Way', onActivate: _otherWayChosen),
      ],
    );
  }

  Widget _regionStep() {
    final selected = _regions.indexWhere((region) => region.$1 == _region);
    return TvStage(
      swapKey: 'region',
      forward: _forward,
      title: 'Region',
      subtitle: 'Choose the region for this display.',
      mark: const TvSideIcon(Icons.public),
      onBack: _back,
      initialFocus: selected < 0 ? 0 : selected,
      choices: [
        for (final (code, label) in _regions)
          TvChoice(
            label: label,
            onActivate: () {
              _pickRegion(code);
            },
          ),
      ],
    );
  }

  Widget _languageStep() {
    final selected =
        _languages.indexWhere((language) => language.$1 == _language);
    return TvStage(
      swapKey: 'language',
      forward: _forward,
      title: 'Language',
      subtitle: 'Choose the language shown on this display.',
      mark: const TvSideIcon(Icons.language),
      onBack: _back,
      initialFocus: selected < 0 ? 0 : selected,
      choices: [
        for (final (code, label) in _languages)
          TvChoice(
            label: label,
            onActivate: () {
              _pickLanguage(code);
            },
          ),
      ],
    );
  }

  Widget _pairStep() {
    final setup = _state.setup;
    if (setup == null) {
      // No setup network: the screen is online already (Ethernet, or a
      // network it knew), or the daemon is still raising it.
      final online = _state.wifiConnected || _state.cloudOnline;
      return TvStage(
        swapKey: 'pair-online',
        forward: _forward,
        title: online ? 'This Display Is Online' : 'Starting Setup',
        subtitle: online
            ? 'No Wi-Fi to set up. Continue to add it to your account.'
            : 'The setup network appears here in a moment.',
        mark: const TvSideIcon(Icons.wifi),
        onBack: _back,
        choices: [
          if (online || kIsWeb)
            TvChoice(label: 'Continue', onActivate: () => _go(_index + 1)),
        ],
      );
    }
    return TvStage(
      swapKey: 'pair',
      forward: _forward,
      title: 'Set Up with Your Phone',
      subtitle:
          'Scan this code with the NEXIQ app. Or join the network below on your phone, open the app and enter the PIN.',
      onBack: _back,
      mark: setup.url.isEmpty ? null : QrMark(data: setup.url),
      status: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          _credential('Network', setup.ssid),
          _credential('Password', setup.psk),
          _credential('PIN', setup.pin),
        ],
      ),
      choices: [
        TvChoice(label: 'Continue', onActivate: () => _go(_index + 1)),
      ],
    );
  }

  Widget _credential(String label, String value) {
    return Padding(
      padding: const EdgeInsets.only(bottom: 10),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.baseline,
        textBaseline: TextBaseline.alphabetic,
        children: [
          SizedBox(
            width: 120,
            child: Text(
              label,
              style: const TextStyle(fontSize: 18, color: TvColors.muted),
            ),
          ),
          Text(
            value,
            style: const TextStyle(
              fontSize: 30,
              fontWeight: FontWeight.w500,
              letterSpacing: 2,
              fontFeatures: [FontFeature.tabularFigures()],
              color: TvColors.ink,
            ),
          ),
        ],
      ),
    );
  }

  Widget _wifiStep() {
    final connected = _state.wifiConnected;
    // Web preview has no phone on the pairing network, so the later screens
    // stay reachable there. The box still hides Continue until Wi-Fi joins.
    final canContinue = connected || kIsWeb;
    return TvStage(
      swapKey: 'wifi',
      forward: _forward,
      title: connected ? 'Connected to Wi-Fi' : 'Waiting for Wi-Fi',
      subtitle: connected
          ? 'This display is online.'
          : 'Use the NEXIQ app on your phone to connect this display to your network.',
      onBack: _back,
      status: connected
          ? Text(
              _state.wifiSsid,
              style: const TextStyle(
                fontSize: 28,
                fontWeight: FontWeight.w500,
                color: TvColors.ink,
              ),
            )
          : const SizedBox(
              width: 28,
              height: 28,
              child: CircularProgressIndicator(
                  strokeWidth: 2.4, color: TvColors.muted),
            ),
      choices: [
        if (canContinue)
          TvChoice(
              label: 'Continue',
              onActivate: () {
                _continueFromWifi();
              }),
      ],
    );
  }

  Widget _updateStep() {
    final ota = _state.ota;
    final notes = ota?.changelog ?? const <String>[];
    final version = ota?.version ?? '';
    return TvStage(
      swapKey: 'update',
      forward: _forward,
      title: 'Update Available',
      subtitle: version.isEmpty
          ? 'A new version is available for this Nexiq Box.'
          : 'Version $version is available.',
      mark: const TvSideIcon(Icons.system_update_alt),
      onBack: _back,
      status: notes.isEmpty ? null : _changelogLine(notes.first),
      choices: [
        TvChoice(
            label: 'Download',
            onActivate: () {
              _chooseUpdate(true);
            }),
        TvChoice(
            label: 'Later',
            onActivate: () {
              _chooseUpdate(false);
            }),
        if (notes.isNotEmpty)
          TvChoice(
            label: 'View changelog',
            onActivate: () {
              _openChangelog(version, notes);
            },
          ),
      ],
    );
  }

  Widget _changelogLine(String line) {
    return Text(
      line,
      style: const TextStyle(fontSize: 16, height: 1.4, color: TvColors.muted),
    );
  }

  Future<void> _openChangelog(String version, List<String> notes) {
    return showDialog<void>(
      context: context,
      barrierColor: const Color(0x661C1C1E),
      builder: (context) => _ChangelogDialog(version: version, notes: notes),
    );
  }

  Widget _nameStep() {
    return TvStage(
      swapKey: 'name',
      forward: _forward,
      title: 'Name This Display',
      subtitle: 'Give this screen a name you will recognise in your dashboard.',
      onBack: _back,
      choices: [
        TvChoice(
          label: 'e.g. Lobby Screen',
          controller: _nameController,
          fieldFocus: _nameFocus,
        ),
        if (_nameController.text.trim().isNotEmpty)
          TvChoice(
            label: 'Continue',
            onActivate: () {
              _saveName();
            },
          ),
      ],
    );
  }

  String _signInSubtitle() {
    if (_state.claimed) {
      return _state.org.isEmpty
          ? 'This display is linked to your account.'
          : 'This display is linked to ${_state.org}.';
    }
    if (_state.claimRejected.isNotEmpty) {
      return claimRejectedMessage(_state.claimRejected);
    }
    final link = linkMessage(
      daemonDown: _daemonDown,
      wifi: _state.wifiConnected,
      cloud: _state.cloudOnline,
    );
    if (link == null) {
      return 'Scan the code with your phone, or enter it in NEXIQ under Displays, Add display.';
    }
    return '$link. The code appears once this display is online, or skip for now.';
  }

  Widget _signInStep() {
    final pairing = _state.claimed ? null : _state.pairing;
    return TvStage(
      swapKey: 'sign-in',
      forward: _forward,
      title: _state.claimed ? 'Added to NEXIQ' : 'Add This Display',
      subtitle: _signInSubtitle(),
      onBack: _back,
      mark: pairing == null || pairing.claimUrl.isEmpty
          ? null
          : QrMark(data: pairing.claimUrl),
      status: _state.claimed || !_state.cloudOnline
          ? null
          : PairingPanel(pairing: pairing),
      choices: [
        TvChoice(
          label: _state.claimed ? 'Continue' : 'Add Later',
          onActivate: () => _go(_index + 1),
        ),
      ],
    );
  }

  Widget _welcomeStep() {
    return TvStage(
      swapKey: 'welcome',
      forward: _forward,
      title: 'Welcome to NEXIQ',
      subtitle: '$_displayName\nTake Control of Your Digital Displays.',
      choices: [
        TvChoice(
          label: 'Get Started',
          onActivate: () {
            _finishSetup();
          },
        ),
      ],
    );
  }
}

class _ChangelogDialog extends StatelessWidget {
  const _ChangelogDialog({required this.version, required this.notes});

  final String version;
  final List<String> notes;

  @override
  Widget build(BuildContext context) {
    return Focus(
      autofocus: true,
      onKeyEvent: (node, event) {
        if (event is! KeyDownEvent) return KeyEventResult.ignored;
        final key = event.logicalKey;
        if (key == LogicalKeyboardKey.escape ||
            key == LogicalKeyboardKey.goBack ||
            key == LogicalKeyboardKey.arrowLeft ||
            key == LogicalKeyboardKey.enter ||
            key == LogicalKeyboardKey.select) {
          Navigator.of(context).pop();
          return KeyEventResult.handled;
        }
        return KeyEventResult.ignored;
      },
      child: Center(
        child: ConstrainedBox(
          constraints: const BoxConstraints(maxWidth: 560),
          child: DecoratedBox(
            decoration: BoxDecoration(
              color: TvColors.canvasTop,
              borderRadius: BorderRadius.circular(28),
              boxShadow: const [
                BoxShadow(
                  color: Color(0x14000000),
                  blurRadius: 22,
                  spreadRadius: -6,
                  offset: Offset(0, 4),
                ),
              ],
            ),
            child: Padding(
              padding: const EdgeInsets.fromLTRB(36, 32, 36, 28),
              child: Column(
                mainAxisSize: MainAxisSize.min,
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  const Text(
                    'Changelog',
                    style: TextStyle(
                      fontSize: 32,
                      height: 1.15,
                      fontWeight: FontWeight.w500,
                      color: TvColors.ink,
                    ),
                  ),
                  if (version.isNotEmpty) ...[
                    const SizedBox(height: 8),
                    Text(
                      'Version $version',
                      style:
                          const TextStyle(fontSize: 16, color: TvColors.muted),
                    ),
                  ],
                  const SizedBox(height: 20),
                  ConstrainedBox(
                    constraints: const BoxConstraints(maxHeight: 280),
                    child: SingleChildScrollView(
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          for (final line in notes)
                            Padding(
                              padding: const EdgeInsets.only(bottom: 10),
                              child: Text(
                                line,
                                style: const TextStyle(
                                  fontSize: 16,
                                  height: 1.4,
                                  color: TvColors.ink,
                                ),
                              ),
                            ),
                        ],
                      ),
                    ),
                  ),
                  const SizedBox(height: 14),
                  GestureDetector(
                    onTap: () => Navigator.of(context).pop(),
                    child: const DecoratedBox(
                      decoration: BoxDecoration(
                        color: Colors.white,
                        borderRadius: BorderRadius.all(Radius.circular(28)),
                        boxShadow: [
                          BoxShadow(
                            color: Color(0x14000000),
                            blurRadius: 22,
                            spreadRadius: -6,
                            offset: Offset(0, 4),
                          ),
                        ],
                      ),
                      child: Padding(
                        padding:
                            EdgeInsets.symmetric(horizontal: 32, vertical: 16),
                        child: Text(
                          'Close',
                          style: TextStyle(
                            fontSize: 17,
                            fontWeight: FontWeight.w500,
                            color: TvColors.ink,
                          ),
                        ),
                      ),
                    ),
                  ),
                ],
              ),
            ),
          ),
        ),
      ),
    );
  }
}
