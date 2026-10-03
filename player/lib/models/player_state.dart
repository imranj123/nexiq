import 'about_info.dart';
import 'ota_state.dart';

/// The setup network, while nexiqd has it up: what the TV shows so a phone
/// can join it and open a session.
class SetupNetwork {
  const SetupNetwork({
    required this.ssid,
    required this.psk,
    required this.pin,
    required this.url,
  });

  final String ssid;
  final String psk;
  final String pin;

  /// What the setup QR code carries (nexiq://setup?...).
  final String url;

  static SetupNetwork? tryParse(Object? json) {
    if (json is! Map) return null;
    final ssid = json['ssid'];
    if (ssid is! String || ssid.isEmpty) return null;
    return SetupNetwork(
      ssid: ssid,
      psk: json['psk'] as String? ?? '',
      pin: json['pin'] as String? ?? '',
      url: json['url'] as String? ?? '',
    );
  }
}

/// Bluetooth setup, as nexiqd reports it (protocol/ble-setup.md).
class BleSetup {
  const BleSetup({required this.phase, this.code = '', this.phone = ''});

  /// advertising, connected, confirm, authorized or locked.
  final String phase;

  /// The 4 digits to match on the phone, in confirm.
  final String code;

  /// What the connected phone calls itself.
  final String phone;

  static BleSetup? tryParse(Object? json) {
    if (json is! Map) return null;
    final phase = json['phase'];
    if (phase is! String || phase.isEmpty) return null;
    return BleSetup(
      phase: phase,
      code: json['code'] as String? ?? '',
      phone: json['phone'] as String? ?? '',
    );
  }
}

/// The code and link an unclaimed screen shows.
class Pairing {
  const Pairing({
    required this.code,
    required this.claimUrl,
    required this.expiresAt,
  });

  final String code;
  final String claimUrl;
  final DateTime expiresAt;

  static Pairing? tryParse(Object? json) {
    if (json is! Map) return null;
    final code = json['code'];
    final expires = DateTime.tryParse('${json['expires_at']}');
    if (code is! String || code.isEmpty || expires == null) return null;
    return Pairing(
      code: code,
      claimUrl: json['claim_url'] as String? ?? '',
      expiresAt: expires,
    );
  }
}

/// Everything nexiqd says about the screen, from its `state` events.
class PlayerState {
  const PlayerState({
    required this.deviceId,
    required this.name,
    required this.setupComplete,
    required this.claimed,
    required this.cloudOnline,
    required this.region,
    required this.language,
    this.org = '',
    this.networkSsid = '',
    this.setup,
    this.pairing,
    this.claimRejected = '',
    this.ota,
    this.power = '',
    this.powerLow = false,
    this.displayOn = true,
    this.identifyUntil,
    this.ble,
    this.about,
  });

  /// Before nexiqd has said anything.
  static const empty = PlayerState(
    deviceId: '',
    name: '',
    setupComplete: false,
    claimed: false,
    cloudOnline: false,
    region: '',
    language: '',
  );

  final String deviceId;
  final String name;
  final bool setupComplete;
  final bool claimed;
  final String org;
  final bool cloudOnline;
  final String networkSsid;
  final SetupNetwork? setup;
  final Pairing? pairing;

  /// Why the phone's claim was not accepted (expired, used, wrong_org, invalid, plan_limit).
  final String claimRejected;
  final String region;
  final String language;
  final OtaStatus? ota;

  /// `reboot`, `shutdown`, or empty when the box is staying up.
  final String power;

  /// The supply is sagging now. The sticky "it happened" bit is not this.
  final bool powerLow;

  /// False when the cloud turned the display off.
  final bool displayOn;

  /// Until when to show who this screen is (the identify command).
  final DateTime? identifyUntil;

  /// Bluetooth setup; null on hardware without it.
  final BleSetup? ble;

  /// The box, for Settings > General > About; null from an older nexiqd.
  final AboutInfo? about;

  bool get wifiConnected => networkSsid.isNotEmpty;
  String get wifiSsid => networkSsid;
  String get pairingCode => pairing?.code ?? '';
  String get ssidAp => setup?.ssid ?? '';

  bool identifying(DateTime now) =>
      identifyUntil != null && now.isBefore(identifyUntil!);

  PlayerState copyWith(
      {OtaStatus? ota, DateTime? identifyUntil, bool clearIdentify = false}) {
    return PlayerState(
      deviceId: deviceId,
      name: name,
      setupComplete: setupComplete,
      claimed: claimed,
      org: org,
      cloudOnline: cloudOnline,
      networkSsid: networkSsid,
      setup: setup,
      pairing: pairing,
      claimRejected: claimRejected,
      region: region,
      language: language,
      ota: ota ?? this.ota,
      power: power,
      powerLow: powerLow,
      displayOn: displayOn,
      identifyUntil:
          clearIdentify ? null : (identifyUntil ?? this.identifyUntil),
      ble: ble,
      about: about,
    );
  }

  static DateTime? _parseIdentifyUntil(Object? raw) {
    if (raw == null) return null;
    if (raw is! String || raw.isEmpty) return null;
    final parsed = DateTime.tryParse(raw);
    if (parsed == null) return null;
    if (!DateTime.now().isBefore(parsed)) return null;
    return parsed;
  }

  factory PlayerState.fromJson(Map<String, dynamic> json) {
    return PlayerState(
      deviceId: json['device_id'] as String? ?? '',
      name: json['name'] as String? ?? '',
      setupComplete: json['setup_complete'] as bool? ?? false,
      claimed: json['claimed'] as bool? ?? false,
      org: json['org'] as String? ?? '',
      cloudOnline: json['cloud_online'] as bool? ?? false,
      networkSsid: json['network_ssid'] as String? ?? '',
      setup: SetupNetwork.tryParse(json['setup']),
      pairing: Pairing.tryParse(json['pairing']),
      claimRejected: json['claim_rejected'] as String? ?? '',
      region: json['region'] as String? ?? '',
      language: json['language'] as String? ?? '',
      ota: OtaStatus.tryParse(json['ota']),
      power: (json['power'] as String? ?? '').trim().toLowerCase(),
      powerLow: json['power_low'] as bool? ?? false,
      displayOn: json['display_on'] as bool? ?? true,
      identifyUntil: _parseIdentifyUntil(json['identify_until']),
      ble: BleSetup.tryParse(json['ble']),
      about: AboutInfo.tryParse(json['about']),
    );
  }
}
