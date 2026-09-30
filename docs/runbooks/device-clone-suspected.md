# Clone suspected

Two units presenting the same key means one SD card or data partition was copied to another. Each
unit then keeps taking the other's session.

## How it is detected

Each session carries the unit's boot id. A new session that replaces a *live* session with a
different boot id is a strike. A reboot rarely counts, because its old session is usually gone by
then. One that isn't yet (the gateway notices a dead socket within 60 s) is why it takes three.

Three strikes within an hour set the device's `clone_suspected_at`. That:

- writes the audit entry `device.clone_suspected`;
- increments `nexiq_device_clone_suspected_total`;
- shows the screen as **Possible clone** in the organization's console.

The units keep working. Nothing is blocked automatically, because a false positive would blank a
customer's screen.

## What to do

1. **Find the units.** In the screen's detail page (or the audit entry), note the device id. Ask the
   organization which physical screens show the same content, or look in the gateway log for
   alternating sessions of that id from different addresses.
2. **Decide which unit keeps the identity.** Usually it's the one the customer installed first.
3. **Give the other a new identity.** On the copy, stop nexiqd, delete
   `/data/nexiq/daemon/identity.key` (or re-flash the card), and start it. It enrolls under a new
   key and shows a new pairing code. Claim it as a new screen.
4. **Clear the flag.** An admin of the organization clicks **Mark as checked** on the screen
   (`DELETE /v1/devices/{id}/clone-suspicion`). This is audited as `device.clone_cleared`.
5. **If the copy was not the customer's** (a stolen card, say), retire the device in Inventory
   instead. Every unit holding that key is then refused (4403). Register the legitimate unit again
   under a fresh key.

## False positives

Two quick, overlapping restarts can produce one or two strikes, but not three within an hour. A
unit whose `/data` is restored from a backup onto the *same* hardware isn't a clone: clear the flag.
