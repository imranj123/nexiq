#include "daemon/models.h"

namespace nexiq {
namespace {

std::string text(const Json& j, const char* key) {
  const auto it = j.find(key);
  return it != j.end() && it->is_string() ? it->get<std::string>() : std::string();
}

bool flag(const Json& j, const char* key, bool otherwise = false) {
  const auto it = j.find(key);
  return it != j.end() && it->is_boolean() ? it->get<bool>() : otherwise;
}

template <class T>
std::optional<T> number(const Json& j, const char* key) {
  const auto it = j.find(key);
  if (it == j.end() || !it->is_number()) return std::nullopt;
  return it->get<T>();
}

const Json* object(const Json& j, std::string_view key) {
  const auto it = j.find(key);
  return it != j.end() && it->is_object() ? &*it : nullptr;
}

}  // namespace

void from_json(const Json& j, DeviceState& s) {
  s.device_id = text(j, "device_id");
  s.name = text(j, "name");
  s.org = text(j, "org");
  s.network_ssid = text(j, "network_ssid");
  s.region = text(j, "region");
  s.language = text(j, "language");
  s.timezone = text(j, "timezone");
  s.power = text(j, "power");
  s.claim_rejected = text(j, "claim_rejected");
  s.identify_until = text(j, "identify_until");
  s.identify_output = text(j, "identify_output");
  s.claimed = flag(j, "claimed");
  s.cloud_online = flag(j, "cloud_online");
  s.setup_complete = flag(j, "setup_complete");
  s.display_on = flag(j, "display_on", true);
  s.can_boot_recovery = flag(j, "can_boot_recovery");
  s.can_factory_reset = flag(j, "can_factory_reset");
  s.power_low = flag(j, "power_low");
  if (const Json* n = object(j, "setup")) {
    s.setup = SetupNetwork{text(*n, "ssid"), text(*n, "psk"), text(*n, "pin"), text(*n, "url")};
  }
  if (const Json* p = object(j, "pairing")) {
    s.pairing = Pairing{text(*p, "code"), text(*p, "claim_url"), text(*p, "expires_at")};
  }
  if (const Json* a = object(j, "about")) {
    AboutInfo about{text(*a, "model"), text(*a, "os_version"), text(*a, "daemon_version"),
                    text(*a, "player_version"), text(*a, "bluetooth")};
    about.uptime_seconds = number<int64_t>(*a, "uptime_seconds");
    about.storage_free_mb = number<int>(*a, "storage_free_mb");
    about.storage_total_mb = number<int>(*a, "storage_total_mb");
    about.memory_used_mb = number<int>(*a, "memory_used_mb");
    about.memory_total_mb = number<int>(*a, "memory_total_mb");
    if (const Json* w = object(*a, "wifi")) {
      about.wifi = Wifi{text(*w, "ssid"), text(*w, "ip"), text(*w, "mac"), number<int>(*w, "signal")};
    }
    s.about = about;
  }
  if (const Json* o = object(j, "ota")) {
    OtaStatus ota{text(*o, "phase"), text(*o, "version"), text(*o, "error"), text(*o, "deferred_until")};
    ota.progress = number<double>(*o, "progress");
    ota.mandatory = flag(*o, "mandatory");
    ota.sideload = flag(*o, "sideload");
    if (const Json* window = object(*o, "install_window")) {
      const auto start = text(*window, "start"), end = text(*window, "end");
      if (!start.empty() && !end.empty()) ota.install_window = start + "–" + end;
    }
    if (const auto it = o->find("changelog"); it != o->end() && it->is_array()) {
      for (const auto& line : *it) {
        if (line.is_string()) ota.changelog.push_back(line.get<std::string>());
      }
    }
    s.ota = ota;
  }
  if (const Json* update = object(j, "last_update"))
    s.last_update =
        UpdateResult{text(*update, "phase"), text(*update, "version"), text(*update, "finished_at")};
  if (const Json* h = object(j, "home"))
    s.home = {flag(*h, "show_home", true), flag(*h, "show_top_shelf", true), flag(*h, "cloud_managed"),
              h->value("tiles", std::vector<std::string>{}), number<int64_t>(*h, "version").value_or(0)};
  if (const Json* b = object(j, "ble"))
    s.ble = BleSetup{text(*b, "phase"), text(*b, "code"), text(*b, "phone"), text(*b, "until")};
  if (const Json* m = object(j, "management")) {
    ManagementState state{flag(*m, "required"), flag(*m, "unlocked"), flag(*m, "pin_configured"),
                          number<int>(*m, "retry_after_s").value_or(0)};
    if (const Json* challenge = object(*m, "challenge")) {
      state.challenge_nonce = text(*challenge, "nonce");
      state.challenge_expires_at = text(*challenge, "expires_at");
    }
    s.management = state;
  } else
    s.management.reset();
}

void from_json(const Json& j, ContentProgram& p) {
  p.manifest_version = number<int>(j, "manifest_version").value_or(0);
  if (const Json* t = object(j, "target")) {
    p.target_kind = text(*t, "kind").empty() ? "none" : text(*t, "kind");
    p.target_ref = text(*t, "ref");
  }
  p.schedule_id = text(j, "schedule_id");
  p.until = text(j, "until");
  p.outputs = Json::object();
  if (const Json* v = object(j, "outputs")) p.outputs = *v;
  if (const Json* v = object(j, "playlists")) p.playlists = *v;
  if (const Json* v = object(j, "layouts")) p.layouts = *v;
  if (const Json* v = object(j, "widgets")) p.widgets = *v;
  if (const Json* assets = object(j, "assets")) {
    for (const auto& [id, a] : assets->items()) {
      if (!a.is_object()) continue;
      p.assets[id] =
          Asset{text(a, "kind"), text(a, "name"), text(a, "url"), text(a, "path"), flag(a, "cached")};
    }
  }
}

void select_output(ContentProgram& program, std::string_view port, bool use_default) {
  const Json* target = object(program.outputs, port);
  if (!target && use_default) return;
  program.target_kind = target ? text(*target, "kind") : "none";
  program.target_ref = target ? text(*target, "ref") : "";
  program.schedule_id.clear();
  program.until.clear();
}

void from_json(const Json& j, DaemonCommand& c) {
  c.name = text(j, "name");
  if (const Json* args = object(j, "args")) c.args = *args;
}

}  // namespace nexiq
