import 'package:flutter/material.dart';

import '../models/ota_state.dart';
import '../models/player_state.dart';
import '../services/daemon.dart';
import '../theme/tv.dart';
import '../widgets/tv_frame.dart';

/// Settings uses the same focus, arrows, and Back row as setup.
/// What "Check for Update" says. The TV only learns of an update once the
/// cloud offers it (a rollout, or Update now in the app), so with none offered
/// it can't claim to be up to date: it says where updates come from.
@visibleForTesting
String updateNote(OtaStatus? ota, {required bool unreachable}) {
  if (unreachable) return 'Can’t reach this Nexiq Box.';
  switch (ota?.phase) {
    case 'offered':
      final v = ota!.version;
      return v.isEmpty ? 'An update is available.' : 'Version $v is available.';
    case 'downloading':
      return 'Downloading the update…';
    case 'verifying':
      return 'Checking the update…';
    case 'deferred':
      return 'The update waits for its install window.';
    case 'installing':
      return 'Installing the update…';
    case 'reboot_pending':
      return 'Restarting to finish the update.';
    case 'confirming':
      return 'Finishing the update…';
    case 'failed':
    case 'rolled_back':
      return "The last update didn't install. Try again from the NEXIQ app.";
  }
  return 'No update waiting. Updates come from the NEXIQ app.';
}

class SettingsScreen extends StatefulWidget {
  const SettingsScreen({
    super.key,
    required this.daemon,
    required this.state,
    required this.onClose,
  });

  final DaemonService daemon;
  final PlayerState state;
  final VoidCallback onClose;

  @override
  State<SettingsScreen> createState() => _SettingsScreenState();
}

enum _Page {
  home,
  general,
  about,
  network,
  account,
  system,
  update,
  wifi,
  name,
  region,
  language
}

class _SettingsScreenState extends State<SettingsScreen> {
  late PlayerState _state;
  _Page _page = _Page.home;
  String _updateNote = '';
  bool _checking = false;
  bool _busy = false;
  String? _activity;
  String? _error;
  VoidCallback? _retry;
  final Map<_Page, int> _focus = {};

  final _name = TextEditingController();
  final _nameFocus = FocusNode();

  @override
  void initState() {
    super.initState();
    _state = widget.state;
    _name.text = _state.name;
    _name.addListener(() {
      if (mounted) setState(() {});
    });
    widget.daemon.state.addListener(_refresh);
  }

  @override
  void dispose() {
    widget.daemon.state.removeListener(_refresh);
    _name.dispose();
    _nameFocus.dispose();
    super.dispose();
  }

  void _open(_Page page) {
    if (_busy) return;
    setState(() {
      _error = null;
      _retry = null;
      _page = page;
      if (page == _Page.name) _name.text = _state.name;
    });
  }

  void _back() {
    if (_busy) return;
    switch (_page) {
      case _Page.home:
        widget.onClose();
        return;
      case _Page.name:
      case _Page.region:
      case _Page.language:
      case _Page.about:
        _open(_Page.general);
        return;
      case _Page.wifi:
        _open(_Page.network);
        return;
      case _Page.update:
        _open(_Page.system);
        return;
      case _Page.general:
      case _Page.network:
      case _Page.account:
      case _Page.system:
        _open(_Page.home);
        return;
    }
  }

  void _refresh() {
    final next = widget.daemon.state.value;
    if (mounted && next != null) setState(() => _state = next);
  }

  Future<bool> _run(
      String activity, Future<void> Function() action, VoidCallback retry,
      {bool waitForRestart = false}) async {
    if (_busy) return false;
    setState(() {
      _busy = true;
      _activity = activity;
      _error = null;
      _retry = null;
    });
    try {
      await action();
      if (!mounted) return false;
      setState(() {
        // Acknowledged power actions keep controls locked until the process
        // stops. An HTTP acknowledgement is not proof the box restarted.
        _busy = waitForRestart;
        _activity = waitForRestart ? 'Waiting for the box…' : null;
      });
      return true;
    } catch (_) {
      if (mounted) {
        setState(() {
          _busy = false;
          _activity = null;
          _error =
              'Couldn’t complete this action. Check the box connection and try again.';
          _retry = retry;
        });
      }
      return false;
    }
  }

  Future<void> _save({String? name, String? region, String? language}) async {
    final saved = await _run(
        'Saving…',
        () => widget.daemon
            .postSetup(name: name, region: region, language: language),
        () => _save(name: name, region: region, language: language));
    if (saved && mounted) {
      _refresh();
      _open(_Page.general);
    }
  }

  Future<void> _setUpWifi() async {
    if (await _run('Starting Wi-Fi setup…', widget.daemon.postNetworkSetup,
            _setUpWifi) &&
        mounted) {
      _open(_Page.wifi);
    }
  }

  Future<void> _sleep() async {
    if (await _run('Putting the display to sleep…',
            () => widget.daemon.postDisplay(false), _sleep) &&
        mounted) {
      widget.onClose();
    }
  }

  Future<void> _power(String action) async {
    await _run(action == 'reboot' ? 'Restarting…' : 'Shutting down…',
        () => widget.daemon.postPower(action), () => _power(action),
        waitForRestart: true);
  }

  Future<void> _checkUpdate() async {
    if (_busy || _checking) return;
    setState(() {
      _page = _Page.update;
      _checking = true;
      _updateNote = '';
    });
    final started = DateTime.now();
    final next = widget.daemon.state.value;
    final failed = !widget.daemon.connected.value;
    final wait =
        const Duration(milliseconds: 700) - DateTime.now().difference(started);
    if (!wait.isNegative) await Future<void>.delayed(wait);
    if (!mounted) return;
    setState(() {
      _checking = false;
      if (next != null) _state = next;
      _updateNote = updateNote(next?.ota, unreachable: failed);
    });
  }

  Future<void> _chooseUpdate(bool download) async {
    if (!await _run(
        download ? 'Starting download…' : 'Deferring update…',
        () => widget.daemon.postOta(download: download),
        () => _chooseUpdate(download))) {
      return;
    }
    if (!mounted) return;
    if (download) {
      await _checkUpdate();
    } else {
      _open(_Page.system);
    }
  }

  String get _title {
    switch (_page) {
      case _Page.home:
        return 'Settings';
      case _Page.general:
        return 'General';
      case _Page.about:
        return 'About';
      case _Page.network:
        return 'Network';
      case _Page.wifi:
        return _state.wifiConnected
            ? 'Connected to Wi-Fi'
            : 'Waiting for Wi-Fi';
      case _Page.account:
        return 'Account';
      case _Page.system:
        return 'System';
      case _Page.update:
        return 'Software Update';
      case _Page.name:
        return 'Name';
      case _Page.region:
        return 'Region';
      case _Page.language:
        return 'Language';
    }
  }

  String? get _subtitle {
    switch (_page) {
      case _Page.home:
        return 'Use the arrow keys to move. Back returns to standby.';
      case _Page.update:
        return _checking ? null : (_updateNote.isEmpty ? null : _updateNote);
      case _Page.network:
        return null;
      case _Page.wifi:
        final setup = _state.setup;
        if (setup != null) {
          return 'Join ${setup.ssid} on your phone (password ${setup.psk}), then enter PIN ${setup.pin} in the NEXIQ app.';
        }
        return _state.wifiConnected
            ? 'This display is online.'
            : 'Use the NEXIQ app on your phone to connect this display to your network.';
      case _Page.name:
        return 'This name is shown on the phone and in admin.';
      default:
        return null;
    }
  }

  List<TvChoice> get _choices {
    switch (_page) {
      case _Page.home:
        return [
          TvChoice(label: 'General', onActivate: () => _open(_Page.general)),
          TvChoice(label: 'Network', onActivate: () => _open(_Page.network)),
          TvChoice(label: 'Account', onActivate: () => _open(_Page.account)),
          TvChoice(label: 'System', onActivate: () => _open(_Page.system)),
          TvChoice(label: 'Sleep Now', onActivate: _sleep),
        ];
      case _Page.general:
        return [
          TvChoice(
            label: _state.name.isEmpty ? 'Name' : 'Name · ${_state.name}',
            onActivate: () => _open(_Page.name),
          ),
          TvChoice(
            label: 'Region · ${_regionLabel(_state.region)}',
            onActivate: () => _open(_Page.region),
          ),
          TvChoice(
            label: 'Language · ${_languageLabel(_state.language)}',
            onActivate: () => _open(_Page.language),
          ),
          TvChoice(label: 'About', onActivate: () => _open(_Page.about)),
        ];
      case _Page.about:
        // What this box is and runs, as Apple TV's Settings > General > About.
        return [
          for (final (label, value)
              in _state.about?.rows() ?? const <(String, String)>[])
            TvChoice(label: '$label · $value', enabled: false),
          TvChoice(
            label: _state.deviceId.isEmpty
                ? 'Device ID'
                : 'Device ID · ${_state.deviceId}',
            enabled: false,
          ),
        ];
      case _Page.network:
        return [
          TvChoice(
            label:
                _state.wifiConnected ? 'Wi-Fi · ${_state.wifiSsid}' : 'Wi-Fi',
            onActivate: () => _open(_Page.wifi),
          ),
          TvChoice(
            label: _state.cloudOnline ? 'Cloud · Online' : 'Cloud · Offline',
            enabled: false,
          ),
          TvChoice(label: 'Set Up Wi-Fi Again', onActivate: _setUpWifi),
        ];
      case _Page.account:
        return [
          TvChoice(
            label: _state.claimed
                ? 'Status · Claimed'
                : 'Status · Waiting for phone',
            enabled: false,
          ),
          if (!_state.claimed && _state.pairingCode.isNotEmpty)
            TvChoice(
                label: 'Pairing code · ${_state.pairingCode}', enabled: false),
        ];
      case _Page.system:
        return [
          TvChoice(label: 'Check for Update', onActivate: _checkUpdate),
          TvChoice(label: 'Restart', onActivate: () => _power('reboot')),
          TvChoice(label: 'Shut Down', onActivate: () => _power('shutdown')),
        ];
      case _Page.update:
        if (_checking) return const [];
        final offered = _state.ota?.phase == 'offered';
        if (!offered) return const [];
        return [
          TvChoice(label: 'Download', onActivate: () => _chooseUpdate(true)),
          TvChoice(label: 'Later', onActivate: () => _chooseUpdate(false)),
        ];
      case _Page.wifi:
        return const [];
      case _Page.name:
        return [
          TvChoice(
              label: 'Display name', controller: _name, fieldFocus: _nameFocus),
          if (_name.text.trim().isNotEmpty)
            TvChoice(
              label: 'Save',
              onActivate: () => _save(name: _name.text.trim()),
            ),
        ];
      case _Page.region:
        return [
          for (final r in _regions)
            TvChoice(label: r.$2, onActivate: () => _save(region: r.$1)),
        ];
      case _Page.language:
        return [
          for (final l in _languages)
            TvChoice(label: l.$2, onActivate: () => _save(language: l.$1)),
        ];
    }
  }

  Widget? get _status {
    if (_busy || _checking) return const TvActivityBar();
    if ((_page == _Page.wifi && !_state.wifiConnected)) {
      return const SizedBox(
        width: 28,
        height: 28,
        child:
            CircularProgressIndicator(strokeWidth: 2.4, color: TvColors.muted),
      );
    }
    if (_page == _Page.wifi) return _wifiMark(_state.wifiSsid);
    return null;
  }

  @override
  Widget build(BuildContext context) {
    return TvStage(
      swapKey: _page.name,
      initialFocus: _focus[_page] ?? 0,
      onFocusChanged: (index) => _focus[_page] = index,
      title: _title,
      subtitle: _error ?? _activity ?? _subtitle,
      onBack: _back,
      dense: true,
      status: _status,
      choices: [
        for (final choice in _choices)
          TvChoice(
              label: choice.label,
              controller: choice.controller,
              fieldFocus: choice.fieldFocus,
              enabled: choice.enabled && !_busy && !_checking,
              onActivate: choice.onActivate),
        if (_retry != null) TvChoice(label: 'Retry', onActivate: _retry),
      ],
    );
  }
}

Widget _wifiMark(String ssid) {
  return Text(
    ssid,
    style: const TextStyle(
      fontSize: 28,
      fontWeight: FontWeight.w500,
      color: TvColors.ink,
    ),
  );
}

String _regionLabel(String code) {
  for (final r in _regions) {
    if (r.$1 == code) return r.$2;
  }
  return code.isEmpty ? 'Not set' : code;
}

String _languageLabel(String code) {
  for (final l in _languages) {
    if (l.$1 == code) return l.$2;
  }
  return code.isEmpty ? 'Not set' : code;
}

const _regions = [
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

const _languages = [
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
