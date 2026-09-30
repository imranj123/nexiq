package app.nexiq.ble

import android.annotation.SuppressLint
import android.bluetooth.BluetoothDevice
import android.bluetooth.BluetoothGatt
import android.bluetooth.BluetoothGattCallback
import android.bluetooth.BluetoothGattCharacteristic
import android.bluetooth.BluetoothGattDescriptor
import android.bluetooth.BluetoothProfile
import android.content.Context
import android.os.Build
import java.util.ArrayDeque
import java.util.UUID

/**
 * One GATT connection to a screen. Android's GATT client does one
 * operation at a time, so every read, write and descriptor write goes
 * through a queue, and each result starts the next.
 */
@SuppressLint("MissingPermission") // the module checks BLUETOOTH_CONNECT first
internal class Link(
  private val context: Context,
  private val device: BluetoothDevice,
  private val events: Events,
) {
  interface Events {
    fun onReady(mtu: Int, service: String)
    fun onFailed(message: String)
    fun onNotify(char: String, value: ByteArray)
    fun onDisconnected()
  }

  private var gatt: BluetoothGatt? = null
  private var service: UUID? = null
  private var mtu = 23
  private var ready = false
  private val ops = ArrayDeque<Op>()
  private var busy: Op? = null

  private sealed class Op {
    abstract val done: (ByteArray?, String?) -> Unit

    class Read(val char: UUID, override val done: (ByteArray?, String?) -> Unit) : Op()
    class Write(val char: UUID, val value: ByteArray, override val done: (ByteArray?, String?) -> Unit) : Op()
    class Subscribe(val char: UUID, override val done: (ByteArray?, String?) -> Unit) : Op()
  }

  val address: String get() = device.address

  fun connect() {
    gatt = device.connectGatt(context, false, callback, BluetoothDevice.TRANSPORT_LE)
  }

  fun read(name: String, done: (ByteArray?, String?) -> Unit) {
    val s = service ?: return done(null, "not connected")
    enqueue(Op.Read(Uuids.char(s, name), done))
  }

  fun write(name: String, value: ByteArray, done: (ByteArray?, String?) -> Unit) {
    val s = service ?: return done(null, "not connected")
    enqueue(Op.Write(Uuids.char(s, name), value, done))
  }

  fun close() {
    gatt?.disconnect()
    gatt?.close()
    gatt = null
    synchronized(ops) {
      ops.forEach { it.done(null, "disconnected") }
      ops.clear()
      busy?.done?.invoke(null, "disconnected")
      busy = null
    }
  }

  private fun enqueue(op: Op) {
    synchronized(ops) {
      ops.add(op)
      if (busy == null) next()
    }
  }

  // Called holding ops.
  private fun next() {
    val op = ops.poll() ?: run { busy = null; return }
    busy = op
    val g = gatt ?: return finish(null, "not connected")
    val char = g.getService(service)?.getCharacteristic(
      when (op) {
        is Op.Read -> op.char
        is Op.Write -> op.char
        is Op.Subscribe -> op.char
      },
    ) ?: return finish(null, "the screen lacks a characteristic")
    val started = when (op) {
      is Op.Read -> g.readCharacteristic(char)
      is Op.Write -> if (Build.VERSION.SDK_INT >= 33) {
        g.writeCharacteristic(char, op.value, BluetoothGattCharacteristic.WRITE_TYPE_DEFAULT) == BluetoothGatt.GATT_SUCCESS
      } else {
        @Suppress("DEPRECATION")
        run {
          char.writeType = BluetoothGattCharacteristic.WRITE_TYPE_DEFAULT
          char.value = op.value
          g.writeCharacteristic(char)
        }
      }
      is Op.Subscribe -> {
        g.setCharacteristicNotification(char, true)
        val cccd = char.getDescriptor(Uuids.CCCD) ?: return finish(null, "no notifications on ${char.uuid}")
        if (Build.VERSION.SDK_INT >= 33) {
          g.writeDescriptor(cccd, BluetoothGattDescriptor.ENABLE_NOTIFICATION_VALUE) == BluetoothGatt.GATT_SUCCESS
        } else {
          @Suppress("DEPRECATION")
          run {
            cccd.value = BluetoothGattDescriptor.ENABLE_NOTIFICATION_VALUE
            g.writeDescriptor(cccd)
          }
        }
      }
    }
    if (!started) finish(null, "the radio is busy")
  }

  // Called holding ops.
  private fun finish(value: ByteArray?, error: String?) {
    val op = busy
    busy = null
    op?.done?.invoke(value, error)
    next()
  }

  private fun done(value: ByteArray?, error: String?) {
    synchronized(ops) { finish(value, error) }
  }

  private val callback = object : BluetoothGattCallback() {
    override fun onConnectionStateChange(g: BluetoothGatt, status: Int, newState: Int) {
      when (newState) {
        BluetoothProfile.STATE_CONNECTED -> g.discoverServices()
        BluetoothProfile.STATE_DISCONNECTED -> {
          if (!ready) events.onFailed("couldn't connect to the screen (status $status)")
          close()
          events.onDisconnected()
        }
      }
    }

    override fun onServicesDiscovered(g: BluetoothGatt, status: Int) {
      val s = listOf(Uuids.SETUP, Uuids.OWNER).firstOrNull { g.getService(it) != null }
      if (status != BluetoothGatt.GATT_SUCCESS || s == null) {
        events.onFailed("that isn't a NEXIQ screen")
        close()
        return
      }
      service = s
      // As large as the screen allows: fewer fragments per message.
      if (!g.requestMtu(517)) subscribe()
    }

    override fun onMtuChanged(g: BluetoothGatt, newMtu: Int, status: Int) {
      if (status == BluetoothGatt.GATT_SUCCESS) mtu = newMtu
      subscribe()
    }

    private fun subscribe() {
      val s = service ?: return
      var left = 2
      val each = { _: ByteArray?, err: String? ->
        if (err != null) {
          events.onFailed(err)
          close()
        } else if (--left == 0) {
          ready = true
          events.onReady(mtu, Uuids.serviceName(s))
        }
      }
      enqueue(Op.Subscribe(Uuids.char(s, "handshake"), each))
      enqueue(Op.Subscribe(Uuids.char(s, "reply"), each))
    }

    @Deprecated("Android 12 and older")
    override fun onCharacteristicRead(g: BluetoothGatt, c: BluetoothGattCharacteristic, status: Int) {
      @Suppress("DEPRECATION")
      onCharacteristicRead(g, c, c.value ?: ByteArray(0), status)
    }

    override fun onCharacteristicRead(g: BluetoothGatt, c: BluetoothGattCharacteristic, value: ByteArray, status: Int) {
      done(if (status == BluetoothGatt.GATT_SUCCESS) value else null, if (status == BluetoothGatt.GATT_SUCCESS) null else "read failed ($status)")
    }

    override fun onCharacteristicWrite(g: BluetoothGatt, c: BluetoothGattCharacteristic, status: Int) {
      done(null, if (status == BluetoothGatt.GATT_SUCCESS) null else "write failed ($status)")
    }

    override fun onDescriptorWrite(g: BluetoothGatt, d: BluetoothGattDescriptor, status: Int) {
      done(null, if (status == BluetoothGatt.GATT_SUCCESS) null else "subscribe failed ($status)")
    }

    @Deprecated("Android 12 and older")
    override fun onCharacteristicChanged(g: BluetoothGatt, c: BluetoothGattCharacteristic) {
      @Suppress("DEPRECATION")
      onCharacteristicChanged(g, c, c.value ?: return)
    }

    override fun onCharacteristicChanged(g: BluetoothGatt, c: BluetoothGattCharacteristic, value: ByteArray) {
      val s = service ?: return
      val name = listOf("handshake", "reply").firstOrNull { Uuids.char(s, it) == c.uuid } ?: return
      events.onNotify(name, value)
    }
  }
}
