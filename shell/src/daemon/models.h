#pragma once

#include <map>
#include <optional>
#include <string>
#include <vector>

#include "ui/screens.h"

namespace nexiq {

// protocol/player-openapi.yaml. Fields the shell doesn't know are ignored;
// absent optional ones stay empty.

struct SetupNetwork {
  std::string ssid, psk, pin, url;
};

struct Pairing {
  std::string code, claim_url, expires_at;
};

struct Wifi {
  std::string ssid, ip, mac;
  std::optional<int> signal;
};

struct AboutInfo {
  std::string model, os_version, daemon_version, player_version, bluetooth;
  std::optional<int> storage_free_mb, storage_total_mb, memory_used_mb, memory_total_mb;
  std::optional<Wifi> wifi;
  std::optional<int64_t> uptime_seconds;
};

struct OtaStatus {
  std::string phase, version, error, deferred_until;
  std::optional<double> progress;
  bool mandatory = false;
  bool sideload = false;
  std::vector<std::string> changelog;
  std::string install_window;
};

struct UpdateResult {
  std::string phase, version, finished_at;
};

struct BleSetup {
  std::string phase, code, phone, until;
};

// Settings > Home: whether the remote's Home opens Home, and whether Home
// shows the Now playing card.
struct HomePrefs {
  bool show_home = true;
  bool show_top_shelf = true;
  bool cloud_managed = false;
  std::vector<std::string> tiles;
  int64_t version = 0;
};

struct ManagementState {
  bool required = false;
  bool unlocked = false;
  bool pin_configured = false;
  int retry_after_s = 0;
  std::string challenge_nonce, challenge_expires_at;
};

struct DeviceState {
  std::string device_id, name, org, network_ssid, region, language, power, claim_rejected, identify_until;
  std::string identify_output;
  std::string timezone;
  bool claimed = false;
  bool cloud_online = false;
  bool setup_complete = false;
  bool display_on = true;
  bool can_boot_recovery = false;
  bool can_factory_reset = false;
  // Undervoltage: the board is being slowed (nexiqd sends it; not yet in the API document).
  bool power_low = false;
  std::optional<SetupNetwork> setup;
  std::optional<Pairing> pairing;
  std::optional<AboutInfo> about;
  std::optional<OtaStatus> ota;
  std::optional<UpdateResult> last_update;
  std::optional<BleSetup> ble;
  HomePrefs home;
  std::optional<ManagementState> management;
};

struct Asset {
  std::string kind, name, url, path;
  bool cached = false;
};

struct ContentProgram {
  int manifest_version = 0;
  std::string target_kind = "none";
  std::string target_ref;
  std::string schedule_id, until;
  Json outputs = Json::object();
  Json playlists = Json::object();
  Json layouts = Json::object();
  Json widgets = Json::object();
  std::map<std::string, Asset> assets;
};

struct DaemonCommand {
  std::string name;
  Json args = Json::object();
};

void from_json(const Json& j, DeviceState& s);
void from_json(const Json& j, ContentProgram& p);
void select_output(ContentProgram& program, std::string_view port, bool use_default);
void from_json(const Json& j, DaemonCommand& c);

}  // namespace nexiq
