package app.nexiq.ble

import android.os.ParcelUuid
import java.util.UUID

/** The protocol's UUIDs (protocol/ble-setup.md). */
internal object Uuids {
  val SETUP: UUID = UUID.fromString("67fb0001-9609-41ce-8011-b56dd681fc4f")
  val OWNER: UUID = UUID.fromString("67fb0002-9609-41ce-8011-b56dd681fc4f")
  val SETUP_PARCEL = ParcelUuid(SETUP)
  val OWNER_PARCEL = ParcelUuid(OWNER)

  /** The Client Characteristic Configuration descriptor, for notifications. */
  val CCCD: UUID = UUID.fromString("00002902-0000-1000-8000-00805f9b34fb")

  /** A characteristic of a service, by name (info, handshake, request, reply). */
  fun char(service: UUID, name: String): UUID {
    val prefix = if (service == OWNER) "67fb02" else "67fb01"
    val n = when (name) {
      "info" -> "01"
      "handshake" -> "02"
      "request" -> "03"
      "reply" -> "04"
      else -> throw IllegalArgumentException("no characteristic $name")
    }
    return UUID.fromString("$prefix$n-9609-41ce-8011-b56dd681fc4f")
  }

  fun serviceName(uuid: UUID): String = if (uuid == OWNER) "owner" else "setup"
}
