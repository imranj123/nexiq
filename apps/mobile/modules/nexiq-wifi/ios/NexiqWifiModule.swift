import ExpoModulesCore
import NetworkExtension

/// Joins a screen's setup network. iOS asks the person to confirm, then joins
/// for this app (joinOnce): the network drops when the app is no longer in the
/// foreground, or when `leave` removes it. Needs the Hotspot Configuration
/// entitlement (added by the module's config plugin).
public class NexiqWifiModule: Module {
  private var joined: String?

  public func definition() -> ModuleDefinition {
    Name("NexiqWifi")

    AsyncFunction("join") { (ssid: String, passphrase: String, promise: Promise) in
      let config = NEHotspotConfiguration(ssid: ssid, passphrase: passphrase, isWEP: false)
      config.joinOnce = true
      NEHotspotConfigurationManager.shared.apply(config) { error in
        if let error = error as NSError?,
           !(error.domain == NEHotspotConfigurationErrorDomain
             && error.code == NEHotspotConfigurationError.alreadyAssociated.rawValue) {
          let declined = error.domain == NEHotspotConfigurationErrorDomain
            && error.code == NEHotspotConfigurationError.userDenied.rawValue
          promise.reject(
            declined ? "ERR_DECLINED" : "ERR_UNAVAILABLE",
            declined ? "Joining \(ssid) was declined." : "Couldn't join \(ssid): \(error.localizedDescription)")
          return
        }
        self.joined = ssid
        promise.resolve(nil)
      }
    }

    AsyncFunction("leave") {
      if let ssid = self.joined {
        NEHotspotConfigurationManager.shared.removeConfiguration(forSSID: ssid)
        self.joined = nil
      }
    }
  }
}
