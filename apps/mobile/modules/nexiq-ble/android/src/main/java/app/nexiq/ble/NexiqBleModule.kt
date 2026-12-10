package app.nexiq.ble

import android.annotation.SuppressLint
import android.app.PendingIntent
import android.bluetooth.BluetoothDevice
import android.bluetooth.BluetoothManager
import android.bluetooth.le.ScanCallback
import android.bluetooth.le.ScanFilter
import android.bluetooth.le.ScanResult
import android.bluetooth.le.ScanSettings
import android.companion.AssociationRequest
import android.companion.BluetoothLeDeviceFilter
import android.companion.CompanionDeviceManager
import android.content.Context
import android.content.Intent
import android.content.IntentSender
import android.os.Build
import android.util.Base64
import expo.modules.kotlin.Promise
import expo.modules.kotlin.exception.CodedException
import expo.modules.kotlin.modules.Module
import expo.modules.kotlin.modules.ModuleDefinition
import java.security.SecureRandom

/**
 * The radio for BLE screen setup (protocol/ble-setup.md). It only moves
 * bytes: the handshake, the records and everything they mean are the app's
 * TypeScript (src/lib/ble), checked against the protocol's vectors. The
 * permissions (BLUETOOTH_SCAN, BLUETOOTH_CONNECT, POST_NOTIFICATIONS) are
 * asked for from JS first.
 */
@SuppressLint("MissingPermission")
class NexiqBleModule : Module() {
  private var link: Link? = null
  private var connecting: Promise? = null
  private var picking: Promise? = null
  private var scanning: ScanCallback? = null
  private val random = SecureRandom()

  private val context: Context
    get() = appContext.reactContext ?: throw CodedException("ERR_NO_CONTEXT", "The app is not ready", null)

  private val manager: BluetoothManager?
    get() = context.getSystemService(Context.BLUETOOTH_SERVICE) as? BluetoothManager

  // A new screen advertises its setup UUID; a claimed one only its token's
  // service data (a legacy advertisement holds one or the other). An empty
  // data filter matches any service data for the UUID.
  private fun filters() = listOf(
    ScanFilter.Builder().setServiceUuid(Uuids.SETUP_PARCEL).build(),
    ScanFilter.Builder().setServiceData(Uuids.OWNER_PARCEL, ByteArray(0)).build(),
  )

  override fun definition() = ModuleDefinition {
    Name("NexiqBle")
    Events("found", "notify", "disconnected", "scanError")

    Function("state") {
      val adapter = manager?.adapter
      when {
        adapter == null -> "unsupported"
        !adapter.isEnabled -> "poweredOff"
        else -> "poweredOn"
      }
    }

    Function("startScan") {
      val scanner = manager?.adapter?.bluetoothLeScanner ?: throw CodedException("ERR_BLE_OFF", "Bluetooth is off", null)
      stopScan()
      val cb = object : ScanCallback() {
        override fun onScanFailed(errorCode: Int) {
          if (scanning === this) scanning = null
          sendEvent("scanError", mapOf("code" to errorCode))
        }
        override fun onScanResult(callbackType: Int, result: ScanResult) = found(result)
        override fun onBatchScanResults(results: MutableList<ScanResult>) = results.forEach(::found)
      }
      scanning = cb
      scanner.startScan(filters(), ScanSettings.Builder().setScanMode(ScanSettings.SCAN_MODE_LOW_LATENCY).build(), cb)
    }

    Function("stopScan") { stopScan() }

    AsyncFunction("connect") { id: String, promise: Promise ->
      val adapter = manager?.adapter ?: return@AsyncFunction promise.reject("ERR_BLE_OFF", "Bluetooth is off", null)
      link?.close()
      stopScan()
      val device: BluetoothDevice = try {
        adapter.getRemoteDevice(id)
      } catch (e: IllegalArgumentException) {
        return@AsyncFunction promise.reject("ERR_NO_DEVICE", "No such screen", e)
      }
      connecting = promise
      val l = Link(context, device, object : Link.Events {
        override fun onReady(mtu: Int, service: String) {
          connecting?.resolve(mapOf("mtu" to mtu, "service" to service))
          connecting = null
        }

        override fun onFailed(message: String) {
          connecting?.reject("ERR_CONNECT", message, null)
          connecting = null
        }

        override fun onNotify(char: String, value: ByteArray) {
          sendEvent("notify", mapOf("char" to char, "value" to Base64.encodeToString(value, Base64.NO_WRAP)))
        }

        override fun onDisconnected() {
          sendEvent("disconnected", mapOf("id" to device.address))
        }
      })
      link = l
      l.connect()
    }

    AsyncFunction("read") { char: String, promise: Promise ->
      val l = link ?: return@AsyncFunction promise.reject("ERR_NOT_CONNECTED", "Not connected to a screen", null)
      l.read(char) { value, err ->
        if (err != null) promise.reject("ERR_READ", err, null) else promise.resolve(Base64.encodeToString(value, Base64.NO_WRAP))
      }
    }

    AsyncFunction("write") { char: String, value: String, promise: Promise ->
      val l = link ?: return@AsyncFunction promise.reject("ERR_NOT_CONNECTED", "Not connected to a screen", null)
      l.write(char, Base64.decode(value, Base64.NO_WRAP)) { _, err ->
        if (err != null) promise.reject("ERR_WRITE", err, null) else promise.resolve(null)
      }
    }

    Function("disconnect") {
      link?.close()
      link = null
    }

    // The handshake's randomness, from the system's CSPRNG (base64).
    Function("randomBytes") { count: Int ->
      val bytes = ByteArray(count.coerceIn(0, 1024))
      random.nextBytes(bytes)
      Base64.encodeToString(bytes, Base64.NO_WRAP)
    }

    // The system's device dialog (CompanionDeviceManager): the closest
    // Android has to the AirPods card. Resolves with the screen's address,
    // or null when the person closes it.
    AsyncFunction("showPicker") { promise: Promise ->
      val activity = appContext.currentActivity ?: return@AsyncFunction promise.reject("ERR_NO_ACTIVITY", "The app is in the background", null)
      val cdm = activity.getSystemService(Context.COMPANION_DEVICE_SERVICE) as? CompanionDeviceManager
        ?: return@AsyncFunction promise.resolve(null)
      val request = AssociationRequest.Builder()
        .addDeviceFilter(BluetoothLeDeviceFilter.Builder().setScanFilter(filters()[0]).build())
        .setSingleDevice(false)
        .build()
      picking = promise
      val callback = object : CompanionDeviceManager.Callback() {
        @Deprecated("API 33 has onAssociationPending")
        override fun onDeviceFound(chooser: IntentSender) {
          activity.startIntentSenderForResult(chooser, PICK, null, 0, 0, 0)
        }

        override fun onAssociationPending(chooser: IntentSender) {
          activity.startIntentSenderForResult(chooser, PICK, null, 0, 0, 0)
        }

        override fun onFailure(error: CharSequence?) {
          picking?.resolve(null)
          picking = null
        }
      }
      if (Build.VERSION.SDK_INT >= 33) {
        cdm.associate(request, activity.mainExecutor, callback)
      } else {
        @Suppress("DEPRECATION")
        cdm.associate(request, callback, null)
      }
    }

    OnActivityResult { _, payload ->
      if (payload.requestCode != PICK) return@OnActivityResult
      val result: ScanResult? = if (Build.VERSION.SDK_INT >= 33) {
        payload.data?.getParcelableExtra(CompanionDeviceManager.EXTRA_DEVICE, ScanResult::class.java)
      } else {
        @Suppress("DEPRECATION")
        payload.data?.getParcelableExtra(CompanionDeviceManager.EXTRA_DEVICE)
      }
      picking?.resolve(result?.device?.address)
      picking = null
    }

    // Background scanning for unclaimed screens: the system keeps scanning
    // while the app is closed and wakes NearbyReceiver with what it finds.
    Function("nearbyNotifications") { Prefs(context).nearbyEnabled }

    Function("setNearbyNotifications") { enabled: Boolean ->
      val prefs = Prefs(context)
      prefs.nearbyEnabled = enabled
      val scanner = manager?.adapter?.bluetoothLeScanner ?: return@Function false
      val pending = PendingIntent.getBroadcast(
        context, 0, Intent(context, NearbyReceiver::class.java),
        PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_MUTABLE,
      )
      if (enabled) {
        val settings = ScanSettings.Builder().setScanMode(ScanSettings.SCAN_MODE_LOW_POWER).build()
        // Registering the same PendingIntent is idempotent. Never stop an
        // existing background scan merely because a landing page regained focus.
        val result = scanner.startScan(listOf(ScanFilter.Builder().setServiceUuid(Uuids.SETUP_PARCEL).build()), settings, pending)
        // A transient failure does not revoke the user's saved opt-in; resume retries it.
        result == 0 || result == ScanCallback.SCAN_FAILED_ALREADY_STARTED
      } else {
        scanner.stopScan(pending)
        false
      }
    }

    OnDestroy {
      stopScan()
      link?.close()
    }
  }

  private fun stopScan() {
    val cb = scanning ?: return
    scanning = null
    manager?.adapter?.bluetoothLeScanner?.stopScan(cb)
  }

  private fun found(r: ScanResult) {
    val record = r.scanRecord ?: return
    val (service, data) = when {
      record.serviceUuids?.contains(Uuids.SETUP_PARCEL) == true -> "setup" to ByteArray(0)
      else -> record.getServiceData(Uuids.OWNER_PARCEL)?.let { "owner" to it } ?: return
    }
    sendEvent(
      "found",
      mapOf(
        "id" to r.device.address, "name" to record.deviceName, "rssi" to r.rssi, "service" to service,
        "data" to Base64.encodeToString(data, Base64.NO_WRAP),
      ),
    )
  }

  companion object {
    private const val PICK = 0x4e58
  }
}
