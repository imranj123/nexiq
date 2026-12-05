// Package hal is the daemon's view of the hardware: the network, power and
// updates. The agent only ever talks to these interfaces, so it runs the
// same on a Raspberry Pi (hal/netmgr, hal/power), in tests and in the
// nexiq-sim simulator (hal/fake).
package hal

import (
	"context"
	"errors"
	"time"
)

// ErrUnsupported is an operation this hardware cannot do.
var ErrUnsupported = errors.New("hal: not supported on this device")

// Network is a Wi-Fi network in range.
type Network struct {
	SSID     string `json:"ssid"`
	Signal   int    `json:"signal"`
	Security string `json:"security"`
}

// SetupAddress is where the setup network's device answers: the phone
// reaches the setup API at http://192.168.4.1:8080.
const SetupAddress = "192.168.4.1"

// Net is the network: the Wi-Fi the screen plays on, and the setup
// network (a WPA2 access point) a phone joins to set it up.
type Net interface {
	// Scan lists networks in range, strongest first, one per SSID.
	Scan(ctx context.Context) ([]Network, error)
	// Join connects to a network (psk "" for an open one) and keeps it for
	// later boots.
	Join(ctx context.Context, ssid, psk string, hidden bool) error
	// StageJoin connects to a network beside the saved one, which it keeps:
	// a change of network that CommitJoin keeps, or RollbackJoin undoes by
	// bringing the saved network back.
	StageJoin(ctx context.Context, ssid, psk string, hidden bool) error
	CommitJoin(ctx context.Context) error
	RollbackJoin(ctx context.Context) error
	// Connected is the SSID the screen is on, or "".
	Connected(ctx context.Context) (string, error)
	// Link is the network the screen is on, for its status: the SSID and
	// signal ("" and 0 off Wi-Fi) and its IPv4 address.
	Link(ctx context.Context) (NetLink, error)
	// StartAP raises the setup network at SetupAddress; StopAP takes it down.
	StartAP(ctx context.Context, ssid, psk string) error
	StopAP(ctx context.Context) error
}

// NetLink is the network a screen is on.
type NetLink struct {
	Interface string
	SSID      string
	// Signal is the Wi-Fi signal, 0-100.
	Signal int
	IP     string
}

// Power restarts or stops the device.
type Power interface {
	Reboot() error
	Poweroff() error
}

// Recoverer asks the root service for a one-shot boot into recovery.
type Recoverer interface{ BootRecovery() error }

// FactoryResetter requests a separate local confirmation in recovery.
type FactoryResetter interface{ BootFactoryReset() error }

// Updater is the A/B update machinery (RAUC). nexiqd runs without
// privileges, so it only asks; root services act.
type Updater interface {
	// Confirm reports the booted slot healthy, so the system marks it good
	// and a slot on trial after an update is kept.
	Confirm() error
	// Install installs a bundle (P10).
	Install(ctx context.Context, bundle string) error
}

// NoUpdater is the Updater of a system without A/B slots (a board booted
// some other way): there is nothing to confirm or install.
type NoUpdater struct{}

// Confirm implements Updater.
func (NoUpdater) Confirm() error { return nil }

// Install implements Updater.
func (NoUpdater) Install(context.Context, string) error { return ErrUnsupported }

// GATT characteristics of a BLE service (protocol/ble-setup.md). A service
// has one of each; the phone reads Info, writes Handshake and Request, and
// is notified on Handshake and Reply.
const (
	CharInfo      = "info"
	CharHandshake = "handshake"
	CharRequest   = "request"
	CharReply     = "reply"
)

// BLEService is a GATT service to publish and advertise.
type BLEService struct {
	// UUID is the service's (and its advertisement's) 128-bit UUID.
	UUID string
	// CharUUIDs names each characteristic's UUID (CharInfo… keys).
	CharUUIDs map[string]string
	// ServiceData goes in the advertisement, under UUID. The radio reads it
	// again at least every minute (it rotates, and says whether a phone is
	// connected).
	ServiceData func() []byte
	// LocalName goes in the scan response; empty sends none.
	LocalName string
	// FastUntil advertises every 100 ms until then, then every second.
	FastUntil time.Time
	// Info answers a read of the Info characteristic.
	Info func() []byte
	// Connect is called for each phone that connects, and runs as long as
	// it wants the connection.
	Connect func(BLEConn)
}

// BLEWrite is one GATT value a phone wrote.
type BLEWrite struct {
	Char  string // CharHandshake or CharRequest
	Value []byte
}

// BLEConn is one phone connected to a service.
type BLEConn interface {
	// Writes delivers what the phone writes, in order; it's closed when the
	// phone goes.
	Writes() <-chan BLEWrite
	// Notify sends one GATT value on a characteristic (CharHandshake,
	// CharReply). Values are at most MTU()-3 bytes.
	Notify(char string, value []byte) error
	// MTU is the ATT MTU agreed with the phone, less anything the stack
	// adds to a notification beyond ATT's 3 bytes: it sizes Notify's values.
	MTU() int
	// Close drops the phone.
	Close() error
}

// BLE is Bluetooth LE as a peripheral: one service at a time.
type BLE interface {
	// Serve publishes and advertises s until ctx ends, then takes it down.
	Serve(ctx context.Context, s BLEService) error
}

// BLEInfo is a BLE that can say which adapter it is, for the TV's About page.
type BLEInfo interface {
	Address() string
}

// NoBLE is the BLE of hardware without a radio (QEMU): setup falls back to
// the setup network.
type NoBLE struct{}

// Serve implements BLE.
func (NoBLE) Serve(context.Context, BLEService) error { return ErrUnsupported }
