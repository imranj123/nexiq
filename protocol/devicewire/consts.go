package devicewire

import "time"

// Version is the protocol's major version: an envelope's "v", and the
// "proto" a device reports in hello.
const Version = 1

// Subprotocol is the WebSocket subprotocol a device must ask for.
const Subprotocol = "nexiq.v1"

// Connection limits.
const (
	// MaxMessage is the largest frame either side accepts.
	MaxMessage = 256 << 10
	// PingEvery is how often the cloud pings; PongWait is how long it waits
	// for any frame before it gives up on the socket.
	PingEvery = 25 * time.Second
	PongWait  = 60 * time.Second
	// AuthTimeout is how long a device has, from the upgrade, to be welcomed.
	AuthTimeout = 10 * time.Second
)

// Close codes the cloud ends a session with.
const (
	CloseAuth             = 4401 // the device could not prove who it is
	CloseRetired          = 4403 // the unit is retired: do not come back soon
	CloseReplaced         = 4409 // a newer session for the same device took over
	CloseUpgradeRequired  = 4426 // the device speaks a protocol the cloud no longer serves
	CloseServiceRestarted = 1012 // the replica is restarting: reconnect after goaway's delay
)

// Message types. C→D: sent by the cloud; D→C: sent by the device.
const (
	TypeChallenge             = "challenge"               // C→D
	TypeHello                 = "hello"                   // D→C
	TypeWelcome               = "welcome"                 // C→D
	TypeAccessToken           = "access_token"            // C→D
	TypeGoaway                = "goaway"                  // C→D
	TypeError                 = "error"                   // both
	TypePairingCode           = "pairing_code"            // C→D
	TypePairingCodeRequest    = "pairing_code_request"    // D→C
	TypeClaimed               = "claimed"                 // C→D
	TypeClaimRejected         = "claim_rejected"          // C→D
	TypeReleased              = "released"                // C→D
	TypeManifestAvailable     = "manifest_available"      // C→D
	TypeManifestApplied       = "manifest_applied"        // D→C
	TypeHomePreferencesSet    = "home_preferences_set"    // D→C
	TypeHomePreferencesResult = "home_preferences_result" // C→D
	TypeCommand               = "command"                 // C→D
	TypeCommandResult         = "command_result"          // D→C
	TypeStatus                = "status"                  // D→C
	TypeMetrics               = "metrics"                 // D→C
	TypeEvent                 = "event"                   // D→C
	TypePopBatch              = "pop_batch"               // D→C
	TypePopAck                = "pop_ack"                 // C→D
	TypeOtaOffer              = "ota_offer"               // C→D
	TypeOtaCancel             = "ota_cancel"              // C→D
	TypeOtaState              = "ota_state"               // D→C
)

// Types lists every message type, for tests and dispatch tables.
var Types = []string{
	TypeChallenge, TypeHello, TypeWelcome, TypeAccessToken, TypeGoaway, TypeError,
	TypePairingCode, TypePairingCodeRequest, TypeClaimed, TypeClaimRejected, TypeReleased,
	TypeManifestAvailable, TypeManifestApplied, TypeCommand, TypeCommandResult,
	TypeHomePreferencesSet, TypeHomePreferencesResult,
	TypeStatus, TypeMetrics, TypeEvent, TypePopBatch, TypePopAck,
	TypeOtaOffer, TypeOtaCancel, TypeOtaState,
}

// Commands a device may be sent.
const (
	CommandDisplayMode       = "display_mode"
	CommandReboot            = "reboot"
	CommandBootRecovery      = "boot_recovery"
	CommandDisplayPower      = "display_power" // args: {"on": bool}
	CommandIdentify          = "identify"      // args: {"seconds": int}
	CommandScreenshot        = "screenshot"
	CommandRefresh           = "refresh"
	CommandClearCache        = "clear_cache"
	CommandKey               = "key" // args: {"key": "up|down|left|right|ok|back|home|settings"}
	CommandUploadLogs        = "upload_logs"
	CommandFactoryReset      = "factory_reset"
	CommandManagementApprove = "management_approve" // args: purpose-bound signed grant, never a service PIN
	CommandWifi              = "wifi"               // args: {"sealed": "v1.…"} (protocol/wifi-seal.md)
)

// Commands lists every command name.
var Commands = []string{
	CommandDisplayMode, CommandReboot, CommandBootRecovery, CommandDisplayPower, CommandIdentify, CommandScreenshot,
	CommandRefresh, CommandClearCache, CommandKey, CommandUploadLogs, CommandFactoryReset, CommandManagementApprove,
	CommandWifi,
}
