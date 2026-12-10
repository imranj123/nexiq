import CoreBluetooth
import Security
import ExpoModulesCore
import UIKit
import UserNotifications
#if canImport(AccessorySetupKit)
import AccessorySetupKit
#endif

private let setupService = CBUUID(string: "67fb0001-9609-41ce-8011-b56dd681fc4f")
private let ownerService = CBUUID(string: "67fb0002-9609-41ce-8011-b56dd681fc4f")

private func charUUID(_ service: CBUUID, _ name: String) -> CBUUID? {
  let prefix = service == ownerService ? "67fb02" : "67fb01"
  let n: String
  switch name {
  case "info": n = "01"
  case "handshake": n = "02"
  case "request": n = "03"
  case "reply": n = "04"
  default: return nil
  }
  return CBUUID(string: "\(prefix)\(n)-9609-41ce-8011-b56dd681fc4f")
}

/// The radio for BLE screen setup (protocol/ble-setup.md). It only moves
/// bytes: the handshake, records and their meaning are the app's TypeScript
/// (src/lib/ble), checked against the protocol's vectors.
public class NexiqBleModule: Module {
  private lazy var radio = Radio(module: self)

  public func definition() -> ModuleDefinition {
    Name("NexiqBle")
    Events("found", "notify", "disconnected", "scanError")

    Function("bluetoothAuthorized") { () -> Bool in CBManager.authorization == .allowedAlways }

    Function("state") { () -> String in self.radio.stateName }

    Function("startScan") { self.radio.startScan() }
    Function("stopScan") { self.radio.stopScan() }

    AsyncFunction("connect") { (id: String, promise: Promise) in self.radio.connect(id, promise) }
    AsyncFunction("read") { (char: String, promise: Promise) in self.radio.read(char, promise) }
    AsyncFunction("write") { (char: String, value: String, promise: Promise) in self.radio.write(char, value, promise) }
    Function("disconnect") { self.radio.disconnect() }

    // The handshake's randomness, from the system's CSPRNG (base64).
    Function("randomBytes") { (count: Int) throws -> String in
      var bytes = [UInt8](repeating: 0, count: max(0, min(count, 1024)))
      guard SecRandomCopyBytes(kSecRandomDefault, bytes.count, &bytes) == errSecSuccess else {
        throw Exception(name: "ERR_RANDOM", description: "The system couldn't make random bytes")
      }
      return Data(bytes).base64EncodedString()
    }

    // The system's accessory card (AccessorySetupKit, iOS 18): resolves with
    // the screen's identifier, or null when closed, or where there is none.
    AsyncFunction("showPicker") { (promise: Promise) in
      #if canImport(AccessorySetupKit)
      if #available(iOS 18.0, *) {
        Picker.shared.show(promise)
        return
      }
      #endif
      promise.resolve(nil)
    }

    Function("nearbyNotifications") { () -> Bool in UserDefaults.standard.bool(forKey: Radio.nearbyKey) }

    AsyncFunction("setNearbyNotifications") { (enabled: Bool, promise: Promise) in
      UserDefaults.standard.set(enabled, forKey: Radio.nearbyKey)
      guard enabled else {
        self.radio.backgroundScan(false)
        promise.resolve(nil)
        return
      }
      UNUserNotificationCenter.current().requestAuthorization(options: [.alert, .sound]) { granted, _ in
        DispatchQueue.main.async {
          UserDefaults.standard.set(granted, forKey: Radio.nearbyKey)
          self.radio.backgroundScan(granted)
          promise.resolve(granted)
        }
      }
    }

    OnDestroy { self.radio.disconnect() }
  }

  fileprivate func emit(_ name: String, _ body: [String: Any?]) {
    sendEvent(name, body as [String: Any])
  }
}

/// CoreBluetooth, restored in the background when nearby notifications are
/// on (the system relaunches the app to hand over discoveries).
final class Radio: NSObject, CBCentralManagerDelegate, CBPeripheralDelegate, UNUserNotificationCenterDelegate {
  static let nearbyKey = "nexiq-ble.nearby"

  /// This install's own URL scheme: the longest NEXIQ one (nexiq-dev in a
  /// development build), so the tap opens this app and not another NEXIQ
  /// install that also answers nexiq://.
  static let scheme: String = {
    let types = Bundle.main.object(forInfoDictionaryKey: "CFBundleURLTypes") as? [[String: Any]] ?? []
    let schemes = types.flatMap { $0["CFBundleURLSchemes"] as? [String] ?? [] }.filter { $0.hasPrefix("nexiq") }
    return (schemes.max { $0.count < $1.count } ?? "nexiq") + ":"
  }()
  private static let near = -70
  private static let throttle: TimeInterval = 60 * 60

  private weak var module: NexiqBleModule?
  private lazy var central = CBCentralManager(
    delegate: self, queue: .main,
    options: [CBCentralManagerOptionRestoreIdentifierKey: "nexiq-ble", CBCentralManagerOptionShowPowerAlertKey: false])

  private var seen: [String: CBPeripheral] = [:]
  private var peripheral: CBPeripheral?
  private var service: CBUUID?
  private var chars: [CBUUID: CBCharacteristic] = [:]
  private var subscribed = 0
  private var connecting: Promise?
  private var reading: Promise?
  private var writing: [Promise] = []
  private var wantScan = false
  private var wantBackground = false

  init(module: NexiqBleModule) {
    self.module = module
    super.init()
    UNUserNotificationCenter.current().delegate = self
    wantBackground = UserDefaults.standard.bool(forKey: Radio.nearbyKey)
    _ = central
  }

  var stateName: String {
    switch central.state {
    case .poweredOn: return "poweredOn"
    case .poweredOff: return "poweredOff"
    case .unauthorized: return "unauthorized"
    case .unsupported: return "unsupported"
    default: return "unknown"
    }
  }

  // MARK: scanning

  func startScan() {
    wantScan = true
    scanIfWanted()
  }

  func stopScan() {
    wantScan = false
    scanIfWanted()
  }

  func backgroundScan(_ on: Bool) {
    wantBackground = on
    scanIfWanted()
  }

  private func scanIfWanted() {
    guard central.state == .poweredOn else { return }
    central.stopScan()
    if wantScan {
      central.scanForPeripherals(withServices: [setupService, ownerService], options: [CBCentralManagerScanOptionAllowDuplicatesKey: true])
    } else if wantBackground {
      // Background scans must name their services; iOS then delivers
      // discoveries even while the app is suspended.
      central.scanForPeripherals(withServices: [setupService], options: nil)
    }
  }

  func centralManagerDidUpdateState(_ central: CBCentralManager) { scanIfWanted() }

  func centralManager(_ central: CBCentralManager, willRestoreState dict: [String: Any]) {
    wantBackground = UserDefaults.standard.bool(forKey: Radio.nearbyKey)
  }

  func centralManager(_ central: CBCentralManager, didDiscover peripheral: CBPeripheral,
                      advertisementData: [String: Any], rssi RSSI: NSNumber) {
    let id = peripheral.identifier.uuidString
    seen[id] = peripheral
    let data = advertisementData[CBAdvertisementDataServiceDataKey] as? [CBUUID: Data] ?? [:]
    let name = advertisementData[CBAdvertisementDataLocalNameKey] as? String ?? peripheral.name
    // A new screen advertises its setup UUID and nothing else (a legacy
    // advertisement holds no more); in the background iOS may move it to
    // the overflow list. A claimed one advertises only its token.
    let uuids = (advertisementData[CBAdvertisementDataServiceUUIDsKey] as? [CBUUID] ?? [])
      + (advertisementData[CBAdvertisementDataOverflowServiceUUIDsKey] as? [CBUUID] ?? [])
    if uuids.contains(setupService) {
      if UIApplication.shared.applicationState != .active {
        maybeNotify(id: id, name: name, rssi: RSSI.intValue)
      }
      module?.emit("found", ["id": id, "name": name, "rssi": RSSI.intValue, "service": "setup", "data": ""])
    } else if let owner = data[ownerService] {
      module?.emit("found", ["id": id, "name": name, "rssi": RSSI.intValue, "service": "owner", "data": owner.base64EncodedString()])
    }
  }

  // MARK: nearby notifications

  private var pendingNotifications = Set<String>()

  private func maybeNotify(id: String, name: String?, rssi: Int) {
    guard UserDefaults.standard.bool(forKey: Radio.nearbyKey), rssi >= Radio.near else { return }
    let key = "nexiq-ble.seen.\(id)"
    let last = UserDefaults.standard.double(forKey: key)
    let now = Date().timeIntervalSince1970
    guard now - last > Radio.throttle, !pendingNotifications.contains(id) else { return }
    pendingNotifications.insert(id)
    let content = UNMutableNotificationContent()
    content.title = "A NEXIQ screen is nearby"
    content.body = name.map { "Tap to set \($0) up." } ?? "Tap to set it up."
    content.sound = .default
    content.userInfo = ["url": "\(Radio.scheme)///add-screen?ble=\(id)"]
    let center = UNUserNotificationCenter.current()
    center.getNotificationSettings { settings in
      guard settings.authorizationStatus == .authorized || settings.authorizationStatus == .provisional else {
        DispatchQueue.main.async { self.pendingNotifications.remove(id) }
        return
      }
      center.add(UNNotificationRequest(identifier: "nexiq-nearby-\(id)", content: content, trigger: nil)) { error in
        DispatchQueue.main.async {
          self.pendingNotifications.remove(id)
          if error == nil { UserDefaults.standard.set(now, forKey: key) }
        }
      }
    }
  }

  func userNotificationCenter(_ center: UNUserNotificationCenter, didReceive response: UNNotificationResponse,
                              withCompletionHandler done: @escaping () -> Void) {
    if let s = response.notification.request.content.userInfo["url"] as? String, let url = URL(string: s) {
      DispatchQueue.main.async { UIApplication.shared.open(url) }
    }
    done()
  }

  func userNotificationCenter(_ center: UNUserNotificationCenter, willPresent notification: UNNotification,
                              withCompletionHandler done: @escaping (UNNotificationPresentationOptions) -> Void) {
    done([.banner, .sound])
  }

  // MARK: one connection

  func connect(_ id: String, _ promise: Promise) {
    disconnect()
    var target = seen[id]
    if target == nil, let uuid = UUID(uuidString: id) {
      target = central.retrievePeripherals(withIdentifiers: [uuid]).first
    }
    guard let p = target else {
      promise.reject("ERR_NO_DEVICE", "No such screen")
      return
    }
    central.stopScan()
    peripheral = p
    connecting = promise
    p.delegate = self
    central.connect(p)
  }

  func disconnect() {
    if let p = peripheral { central.cancelPeripheralConnection(p) }
    fail("disconnected")
    peripheral = nil
    service = nil
    chars = [:]
    subscribed = 0
    scanIfWanted()
  }

  private func fail(_ message: String) {
    connecting?.reject("ERR_CONNECT", message)
    connecting = nil
    reading?.reject("ERR_READ", message)
    reading = nil
    writing.forEach { $0.reject("ERR_WRITE", message) }
    writing = []
  }

  func centralManager(_ central: CBCentralManager, didConnect peripheral: CBPeripheral) {
    peripheral.discoverServices([setupService, ownerService])
  }

  func centralManager(_ central: CBCentralManager, didFailToConnect peripheral: CBPeripheral, error: Error?) {
    fail(error?.localizedDescription ?? "couldn't connect to the screen")
  }

  func centralManager(_ central: CBCentralManager, didDisconnectPeripheral peripheral: CBPeripheral, error: Error?) {
    guard peripheral == self.peripheral else { return }
    fail("the screen disconnected")
    self.peripheral = nil
    module?.emit("disconnected", ["id": peripheral.identifier.uuidString])
    scanIfWanted()
  }

  func peripheral(_ peripheral: CBPeripheral, didDiscoverServices error: Error?) {
    guard let s = peripheral.services?.first(where: { $0.uuid == setupService || $0.uuid == ownerService }) else {
      fail("that isn't a NEXIQ screen")
      return
    }
    service = s.uuid
    peripheral.discoverCharacteristics(nil, for: s)
  }

  func peripheral(_ peripheral: CBPeripheral, didDiscoverCharacteristicsFor s: CBService, error: Error?) {
    for c in s.characteristics ?? [] { chars[c.uuid] = c }
    guard let svc = service,
          let hs = charUUID(svc, "handshake").flatMap({ chars[$0] }),
          let rp = charUUID(svc, "reply").flatMap({ chars[$0] }) else {
      fail("the screen lacks a characteristic")
      return
    }
    peripheral.setNotifyValue(true, for: hs)
    peripheral.setNotifyValue(true, for: rp)
  }

  func peripheral(_ peripheral: CBPeripheral, didUpdateNotificationStateFor c: CBCharacteristic, error: Error?) {
    if let error = error {
      fail(error.localizedDescription)
      return
    }
    subscribed += 1
    guard subscribed == 2, let svc = service else { return }
    let mtu = peripheral.maximumWriteValueLength(for: .withResponse) + 3
    connecting?.resolve(["mtu": mtu, "service": svc == ownerService ? "owner" : "setup"])
    connecting = nil
  }

  func read(_ char: String, _ promise: Promise) {
    guard let p = peripheral, let svc = service, let uuid = charUUID(svc, char), let c = chars[uuid] else {
      promise.reject("ERR_NOT_CONNECTED", "Not connected to a screen")
      return
    }
    reading = promise
    p.readValue(for: c)
  }

  func write(_ char: String, _ value: String, _ promise: Promise) {
    guard let p = peripheral, let svc = service, let uuid = charUUID(svc, char), let c = chars[uuid],
          let data = Data(base64Encoded: value) else {
      promise.reject("ERR_NOT_CONNECTED", "Not connected to a screen")
      return
    }
    writing.append(promise)
    p.writeValue(data, for: c, type: .withResponse)
  }

  func peripheral(_ peripheral: CBPeripheral, didWriteValueFor c: CBCharacteristic, error: Error?) {
    guard !writing.isEmpty else { return }
    let promise = writing.removeFirst()
    if let error = error { promise.reject("ERR_WRITE", error.localizedDescription) } else { promise.resolve(nil) }
  }

  func peripheral(_ peripheral: CBPeripheral, didUpdateValueFor c: CBCharacteristic, error: Error?) {
    guard let svc = service else { return }
    if c.uuid == charUUID(svc, "info") {
      if let error = error {
        reading?.reject("ERR_READ", error.localizedDescription)
      } else {
        reading?.resolve((c.value ?? Data()).base64EncodedString())
      }
      reading = nil
      return
    }
    let name = c.uuid == charUUID(svc, "handshake") ? "handshake" : c.uuid == charUUID(svc, "reply") ? "reply" : nil
    if let name = name, let value = c.value {
      module?.emit("notify", ["char": name, "value": value.base64EncodedString()])
    }
  }
}

#if canImport(AccessorySetupKit)
/// AccessorySetupKit's card: the system draws it, like AirPods' setup.
@available(iOS 18.0, *)
final class Picker {
  static let shared = Picker()
  private let session = ASAccessorySession()
  private var active = false
  private var promise: Promise?

  func show(_ promise: Promise) {
    self.promise?.resolve(nil)
    self.promise = promise
    if !active {
      active = true
      session.activate(on: .main) { [weak self] event in self?.handle(event) }
    }
    let descriptor = ASDiscoveryDescriptor()
    descriptor.bluetoothServiceUUID = setupService
    let image = UIImage(systemName: "tv") ?? UIImage()
    let item = ASPickerDisplayItem(name: "NEXIQ Screen", productImage: image, descriptor: descriptor)
    session.showPicker(for: [item]) { [weak self] error in
      if error != nil { self?.finish(nil) }
    }
  }

  private func handle(_ event: ASAccessoryEvent) {
    switch event.eventType {
    case .accessoryAdded, .accessoryChanged:
      finish(event.accessory?.bluetoothIdentifier?.uuidString)
    case .pickerDidDismiss:
      finish(nil)
    default:
      break
    }
  }

  private func finish(_ id: String?) {
    promise?.resolve(id)
    promise = nil
  }
}
#endif
