// Package sdnotify tells systemd how the daemon is doing (sd_notify(3)):
// READY once it is up, WATCHDOG while it is healthy, so a wedged daemon is
// restarted. Without NOTIFY_SOCKET (not under systemd) every call is a no-op.
package sdnotify

import (
	"net"
	"os"
	"strconv"
	"time"
)

// Send writes one notification. It reports whether systemd was there.
func Send(state string) (bool, error) {
	socket := os.Getenv("NOTIFY_SOCKET")
	if socket == "" {
		return false, nil
	}
	if socket[0] == '@' {
		socket = "\x00" + socket[1:] // an abstract socket
	}
	conn, err := net.DialUnix("unixgram", nil, &net.UnixAddr{Name: socket, Net: "unixgram"})
	if err != nil {
		return false, err
	}
	defer func() { _ = conn.Close() }()
	if _, err := conn.Write([]byte(state)); err != nil {
		return false, err
	}
	return true, nil
}

// Ready says the daemon is up.
func Ready() { _, _ = Send("READY=1") }

// Status shows a line in `systemctl status`.
func Status(s string) { _, _ = Send("STATUS=" + s) }

// Watchdog says the daemon is healthy.
func Watchdog() { _, _ = Send("WATCHDOG=1") }

// Stopping says the daemon is shutting down.
func Stopping() { _, _ = Send("STOPPING=1") }

// WatchdogInterval is how often to call Watchdog: half of WatchdogSec, or 0
// when systemd set no watchdog for this process.
func WatchdogInterval() time.Duration {
	usec, err := strconv.ParseInt(os.Getenv("WATCHDOG_USEC"), 10, 64)
	if err != nil || usec <= 0 {
		return 0
	}
	if pid := os.Getenv("WATCHDOG_PID"); pid != "" && pid != strconv.Itoa(os.Getpid()) {
		return 0
	}
	return time.Duration(usec) * time.Microsecond / 2
}
