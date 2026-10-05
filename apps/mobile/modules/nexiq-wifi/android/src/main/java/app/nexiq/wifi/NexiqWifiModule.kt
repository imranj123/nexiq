package app.nexiq.wifi

import android.Manifest
import android.content.Context
import android.content.pm.PackageManager
import android.net.ConnectivityManager
import android.net.Network
import android.net.NetworkCapabilities
import android.net.NetworkRequest
import android.net.wifi.WifiManager
import android.net.wifi.WifiNetworkSpecifier
import android.os.Build
import expo.modules.kotlin.Promise
import expo.modules.kotlin.exception.CodedException
import expo.modules.kotlin.modules.Module
import expo.modules.kotlin.modules.ModuleDefinition

/**
 * Joins a screen's setup network for this app only.
 *
 * Android 10+ asks the person to confirm a WifiNetworkSpecifier request; the
 * network it yields has no internet, so the process is bound to it (every
 * socket the app opens goes to the screen) until [leave].
 */
class NexiqWifiModule : Module() {
  private var callback: ConnectivityManager.NetworkCallback? = null

  private val connectivity: ConnectivityManager
    get() = appContext.reactContext?.getSystemService(Context.CONNECTIVITY_SERVICE) as? ConnectivityManager
      ?: throw CodedException("ERR_NO_CONTEXT", "The app is not ready", null)

  override fun definition() = ModuleDefinition {
    Name("NexiqWifi")

    AsyncFunction("join") { ssid: String, passphrase: String, promise: Promise ->
      if (Build.VERSION.SDK_INT < Build.VERSION_CODES.Q) {
        promise.reject("ERR_UNSUPPORTED", "Join ${ssid} in Settings on this Android version.", null)
        return@AsyncFunction
      }
      release()
      val specifier = WifiNetworkSpecifier.Builder()
        .setSsid(ssid)
        .setWpa2Passphrase(passphrase)
        .build()
      val request = NetworkRequest.Builder()
        .addTransportType(NetworkCapabilities.TRANSPORT_WIFI)
        .removeCapability(NetworkCapabilities.NET_CAPABILITY_INTERNET)
        .setNetworkSpecifier(specifier)
        .build()
      var settled = false
      val cb = object : ConnectivityManager.NetworkCallback() {
        override fun onAvailable(network: Network) {
          connectivity.bindProcessToNetwork(network)
          if (!settled) {
            settled = true
            promise.resolve(null)
          }
        }

        override fun onUnavailable() {
          if (!settled) {
            settled = true
            promise.reject("ERR_UNAVAILABLE", "Couldn't join ${ssid}. Check the password on the screen, or join it in Settings.", null)
          }
          release()
        }

        override fun onLost(network: Network) {
          connectivity.bindProcessToNetwork(null)
        }
      }
      callback = cb
      // Gives up (onUnavailable) if the person doesn't confirm within a minute.
      connectivity.requestNetwork(request, cb, 60_000)
    }

    // The screens' setup networks in range (NEXIQ-XXXX), strongest first, so
    // the person picks one instead of typing its name. A fresh scan is asked
    // for each time; Android throttles them, and the last results come back
    // meanwhile. Needs NEARBY_WIFI_DEVICES (13+) or location (12 and older).
    AsyncFunction("scan") {
      val context = appContext.reactContext
        ?: throw CodedException("ERR_NO_CONTEXT", "The app is not ready", null)
      val permission = if (Build.VERSION.SDK_INT >= 33) Manifest.permission.NEARBY_WIFI_DEVICES
        else Manifest.permission.ACCESS_FINE_LOCATION
      if (context.checkSelfPermission(permission) != PackageManager.PERMISSION_GRANTED) {
        throw CodedException("ERR_PERMISSION", "Allow NEXIQ to find nearby devices to list screens.", null)
      }
      val wifi = context.applicationContext.getSystemService(Context.WIFI_SERVICE) as WifiManager
      @Suppress("DEPRECATION")
      wifi.startScan()
      @Suppress("DEPRECATION")
      wifi.scanResults
        .mapNotNull { result ->
          val ssid = if (Build.VERSION.SDK_INT >= 33) result.wifiSsid?.toString()?.trim('"') else result.SSID
          if (ssid.isNullOrEmpty() || !ssid.startsWith("NEXIQ-")) null
          else mapOf("ssid" to ssid, "level" to WifiManager.calculateSignalLevel(result.level, 5))
        }
        .groupBy { it["ssid"] as String }
        .map { (_, same) -> same.maxBy { it["level"] as Int } }
        .sortedByDescending { it["level"] as Int }
    }

    AsyncFunction("leave") {
      release()
    }

    OnDestroy {
      release()
    }
  }

  private fun release() {
    val cb = callback ?: return
    callback = null
    runCatching { connectivity.bindProcessToNetwork(null) }
    runCatching { connectivity.unregisterNetworkCallback(cb) }
  }
}
