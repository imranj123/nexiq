package devicewire

import (
	"encoding/json"
	"time"
)

// ── Session ──────────────────────────────────────────────────────────

// Challenge is the cloud's first frame: a nonce the device signs in hello.
type Challenge struct {
	Nonce      string    `json:"nonce"` // base64url, 32 random bytes
	ServerTime time.Time `json:"server_time"`
}

// Versions are the software a device runs.
type Versions struct {
	OS     string `json:"os,omitempty"`
	Daemon string `json:"daemon"`
	Player string `json:"player,omitempty"`
	Proto  int    `json:"proto"`
}

// Hello proves the device holds the key its id is derived from, and says
// what it runs and how far it has got.
type Hello struct {
	DeviceID     string   `json:"device_id"`
	PublicKey    string   `json:"public_key"` // base64 (std) DER SubjectPublicKeyInfo
	Sig          string   `json:"sig"`        // base64 (std) ASN.1 ECDSA over HelloDigest
	BootID       string   `json:"boot_id"`
	Serial       string   `json:"serial,omitempty"`
	Board        string   `json:"board,omitempty"`
	Versions     Versions `json:"versions"`
	Slot         string   `json:"slot,omitempty"`
	Capabilities []string `json:"capabilities"`
	// Compatible is the RAUC compatible string of the system: which update
	// bundles fit it (with the "ota" capability).
	Compatible      string `json:"compatible,omitempty"`
	Timezone        string `json:"timezone,omitempty"`
	ManifestVersion int64  `json:"manifest_version"`
	PopAckedSeq     int64  `json:"pop_acked_seq"`
	ClaimIntent     string `json:"claim_intent,omitempty"`
	// SealingKey is the key Wi-Fi credentials relayed by the cloud are sealed
	// to (base64 DER SPKI, protocol/wifi-seal.md); with the "wifi" capability.
	SealingKey string `json:"sealing_key,omitempty"`
}

// Device states in welcome.
const (
	StateUnclaimed = "unclaimed"
	StateClaimed   = "claimed"
)

// Org names the organization a claimed device belongs to.
type Org struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// DeviceConfig is how the cloud wants a device to behave.
type DeviceConfig struct {
	MetricsIntervalS int              `json:"metrics_interval_s"`
	Pop              bool             `json:"pop"`
	Home             *HomePreferences `json:"home,omitempty"`
	HomeVersion      *int64           `json:"home_version,omitempty"`
}

type HomePreferencesSet struct {
	OrganizationID string          `json:"organization_id"`
	Version        int64           `json:"version"`
	Preferences    HomePreferences `json:"preferences"`
}

type HomePreferencesResult struct {
	Status  string `json:"status"`
	Version int64  `json:"version,omitempty"`
}

const (
	HomeSaved    = "saved"
	HomeConflict = "conflict"
)

// HomePreferences is the cloud-managed order of the visible service tiles.
type HomePreferences struct {
	ShowHome     bool     `json:"show_home"`
	ShowTopShelf bool     `json:"show_top_shelf"`
	Tiles        []string `json:"tiles" minItems:"1" maxItems:"6"`
}

// Valid keeps management reachable and rejects ambiguous tile orders.
func (p HomePreferences) Valid() bool {
	seen := make(map[string]bool, len(p.Tiles))
	for _, tile := range p.Tiles {
		switch tile {
		case "playback", "network", "cloud", "output", "storage", "settings":
		default:
			return false
		}
		if seen[tile] {
			return false
		}
		seen[tile] = true
	}
	return seen["settings"]
}

// AccessToken authorizes the device's HTTPS calls (the manifest). The cloud
// sends a fresh one before the last expires.
type AccessToken struct {
	Token     string    `json:"token"`
	ExpiresAt time.Time `json:"expires_at"`
}

// Welcome ends the handshake.
type Welcome struct {
	State           string       `json:"state"`
	Org             *Org         `json:"org,omitempty"`
	DeviceName      string       `json:"device_name"`
	Timezone        string       `json:"timezone,omitempty"`
	Config          DeviceConfig `json:"config"`
	ManifestVersion int64        `json:"manifest_version"`
	AccessToken     AccessToken  `json:"access_token"`
	// BLE is set for a claimed screen: how it advertises and what it offers
	// over Bluetooth (protocol/ble-setup.md).
	BLE *WelcomeBLE `json:"ble,omitempty"`
}

// WelcomeBLE is a claimed screen's Bluetooth: the organization's beacon key
// (32 bytes) and whether to offer the owner service.
type WelcomeBLE struct {
	BeaconKey    []byte `json:"beacon_key"`
	OwnerService bool   `json:"owner_service"`
}

// Goaway asks the device to reconnect after a delay (the replica is going).
type Goaway struct {
	ReconnectAfterMS int `json:"reconnect_after_ms"`
}

// Error reports a frame that could not be acted on; the envelope's re names it.
type Error struct {
	Code      string `json:"code"`
	Message   string `json:"message,omitempty"`
	Retryable bool   `json:"retryable"`
}

// ── Pairing ──────────────────────────────────────────────────────────

// PairingCode is what an unclaimed screen shows: a code to type, and a link
// to scan.
type PairingCode struct {
	Code      string    `json:"code"` // XXXX-XXXX
	ClaimURL  string    `json:"claim_url"`
	ExpiresAt time.Time `json:"expires_at"`
}

// PairingCodeRequest asks for a new code (the last expired).
type PairingCodeRequest struct{}

// Claimed tells the device an organization claimed it.
type Claimed struct {
	Org        Org    `json:"org"`
	DeviceName string `json:"device_name"`
}

// Claim rejection reasons.
const (
	RejectExpired  = "expired"
	RejectUsed     = "used"
	RejectWrongOrg = "wrong_org"
	RejectInvalid  = "invalid"
	// RejectPlanLimit: the organization has all the screens its plan
	// allows.
	RejectPlanLimit = "plan_limit"
)

// ClaimRejected answers a claim intent presented in hello that can't be used.
type ClaimRejected struct {
	Reason string `json:"reason"`
}

// Released tells the device it no longer belongs to an organization.
type Released struct{}

// ── Content ──────────────────────────────────────────────────────────

// ManifestAvailable says a new manifest is ready to fetch.
type ManifestAvailable struct {
	Version int64  `json:"version"`
	ETag    string `json:"etag"`
}

// Manifest outcomes.
const (
	ManifestApplied = "applied"
	ManifestPartial = "partial"
	ManifestFailed  = "failed"
)

// ManifestAppliedReport is the manifest_applied payload: what the device
// made of a manifest.
type ManifestAppliedReport struct {
	Version       int64    `json:"version"`
	Status        string   `json:"status"`
	MissingAssets []string `json:"missing_assets,omitempty"`
	Error         string   `json:"error,omitempty"`
}

// ── Commands ─────────────────────────────────────────────────────────

// Command asks the device to act once.
type Command struct {
	CommandID string          `json:"command_id"`
	Name      string          `json:"name"`
	Args      json.RawMessage `json:"args,omitempty"`
	ExpiresAt time.Time       `json:"expires_at"`
}

// Command outcomes.
const (
	CommandSucceeded = "succeeded"
	// Accepted confirms forwarding to the player, without execution receipt.
	CommandAccepted    = "accepted"
	CommandFailed      = "failed"
	CommandUnsupported = "unsupported"
)

// CommandResult answers a command.
type CommandResult struct {
	CommandID string          `json:"command_id"`
	Status    string          `json:"status"`
	Error     string          `json:"error,omitempty"`
	Result    json.RawMessage `json:"result,omitempty"`
}

// ── Telemetry ────────────────────────────────────────────────────────

// NetStatus is the device's network.
type NetStatus struct {
	Interface string `json:"interface,omitempty"`
	SSID      string `json:"ssid,omitempty"`
	Signal    int    `json:"signal,omitempty"`
	IP        string `json:"ip,omitempty"`
	// WifiChange is the last Wi-Fi change, kept for 10 minutes.
	WifiChange *WifiChange `json:"wifi_change,omitempty"`
}

// Wi-Fi change states and errors (protocol/wifi-seal.md).
const (
	WifiJoining  = "joining"
	WifiChecking = "checking"
	WifiJoined   = "joined"
	WifiFailed   = "failed"

	WifiErrJoinFailed = "join_failed"
	WifiErrNoInternet = "no_internet"
	WifiErrTimeout    = "timeout"
)

// WifiChange is how a change of network went. Restored is the network the
// screen went back to after a failure ("" when it raised the setup network).
type WifiChange struct {
	State    string    `json:"state"`
	SSID     string    `json:"ssid"`
	Error    string    `json:"error,omitempty"`
	Restored string    `json:"restored,omitempty"`
	At       time.Time `json:"at"`
}

// DisplayStatus is the attached screen.
type DisplayStatus struct {
	On      bool           `json:"on"`
	Width   int            `json:"width,omitempty"`
	Height  int            `json:"height,omitempty"`
	Outputs []OutputStatus `json:"outputs,omitempty"`
}

// OutputStatus is the shell's last measured state for a physical output.
// DisplayModeRequest is a live, owner-authorized mode operation. Confirmations
// name the original trial; unrelated or delayed requests cannot keep a new mode.
type DisplayModeRequest struct {
	Action    string `json:"action"`
	Output    string `json:"output,omitempty"`
	Mode      string `json:"mode,omitempty"`
	TrialID   string `json:"trial_id,omitempty"`
	RequestID string `json:"request_id,omitempty"`
}

type OutputStatus struct {
	Playback     string   `json:"playback,omitempty"`
	ModeControl  bool     `json:"mode_control,omitempty"`
	TrialID      string   `json:"trial_id,omitempty"`
	TrialState   string   `json:"trial_state,omitempty"`
	TrialSeconds int      `json:"trial_seconds,omitempty"`
	Port         string   `json:"port"`
	Connected    bool     `json:"connected"`
	Primary      bool     `json:"primary"`
	ActiveMode   string   `json:"active_mode,omitempty"`
	Modes        []string `json:"modes,omitempty"`
	Worker       string   `json:"worker,omitempty"` // starting | presenting | restarting
}

// StorageStatus is the data partition.
type StorageStatus struct {
	FreeMB  int64 `json:"free_mb"`
	TotalMB int64 `json:"total_mb"`
}

// Playing is what the device shows now.
type Playing struct {
	Kind   string `json:"kind"` // playlist | layout | none
	Ref    string `json:"ref,omitempty"`
	ItemID string `json:"item_id,omitempty"`
}

// Status is sent when any of it changes.
type SystemStatus struct {
	ManagementUnlocked bool   `json:"management_unlocked"`
	CanBootRecovery    bool   `json:"can_boot_recovery"`
	CanFactoryReset    bool   `json:"can_factory_reset"`
	Power              string `json:"power,omitempty"`
	HomeVersion        int64  `json:"home_version"`
}

type Status struct {
	System    *SystemStatus  `json:"system,omitempty"`
	Net       *NetStatus     `json:"net,omitempty"`
	Display   *DisplayStatus `json:"display,omitempty"`
	NTPSynced bool           `json:"ntp_synced"`
	Storage   *StorageStatus `json:"storage,omitempty"`
	Playing   *Playing       `json:"playing,omitempty"`
}

// Decoders counts frames decoded in hardware and in software.
type Decoders struct {
	HW int64 `json:"hw"`
	SW int64 `json:"sw"`
}

// Metrics are sampled every config.metrics_interval_s.
type Metrics struct {
	CPUPct     float64   `json:"cpu_pct"`
	TempC      float64   `json:"temp_c,omitempty"`
	Throttled  bool      `json:"throttled"`
	MemUsedMB  int64     `json:"mem_used_mb"`
	MemTotalMB int64     `json:"mem_total_mb"`
	UptimeS    int64     `json:"uptime_s"`
	Decoder    *Decoders `json:"decoder,omitempty"`
}

// Event levels.
const (
	LevelInfo  = "info"
	LevelWarn  = "warn"
	LevelError = "error"
)

// Event is something the device wants an operator to know.
type Event struct {
	Level string         `json:"level"`
	Code  string         `json:"code"`
	Ctx   map[string]any `json:"ctx,omitempty"`
}

// ── Proof of play ────────────────────────────────────────────────────

// Play outcomes.
const (
	PlayPlayed  = "played"
	PlaySkipped = "skipped"
	PlayError   = "error"
)

// PlayEvent is one item shown (or not) on the screen.
type PlayEvent struct {
	Seq           int64     `json:"seq"`
	StartedAt     time.Time `json:"started_at"`
	DurationMS    int64     `json:"duration_ms"`
	PlaylistID    string    `json:"playlist_id,omitempty"`
	ItemID        string    `json:"item_id,omitempty"`
	LayoutID      string    `json:"layout_id,omitempty"`
	ZoneID        string    `json:"zone_id,omitempty"`
	AssetID       string    `json:"asset_id,omitempty"`
	AssetSHA256   string    `json:"asset_sha256,omitempty"`
	Outcome       string    `json:"outcome"`
	ClockUnsynced bool      `json:"clock_unsynced,omitempty"`
}

// PopBatch carries play events in sequence order.
type PopBatch struct {
	BatchSeq int64       `json:"batch_seq"`
	Events   []PlayEvent `json:"events"`
}

// PopAck says every event up to and including UpToSeq is stored.
type PopAck struct {
	UpToSeq int64 `json:"up_to_seq"`
}

// ── OTA (acted on from P10) ──────────────────────────────────────────

// Bundle is an update image.
type Bundle struct {
	SHA256 string `json:"sha256"`
	Size   int64  `json:"size"`
}

// Window is when an update may install, in the device's local time.
type Window struct {
	Start string `json:"start"` // HH:MM
	End   string `json:"end"`
}

// OtaOffer offers an update.
type OtaOffer struct {
	// Recovery marks a separately approved rescue release.
	Recovery      bool    `json:"recovery,omitempty"`
	Authorization string  `json:"authorization,omitempty"`
	OfferID       string  `json:"offer_id"`
	Version       string  `json:"version"`
	Channel       string  `json:"channel"`
	Compatible    string  `json:"compatible"`
	Bundle        Bundle  `json:"bundle"`
	Mandatory     bool    `json:"mandatory"`
	Window        *Window `json:"window,omitempty"`
}

// OtaCancel withdraws an offer.
type OtaCancel struct {
	OfferID string `json:"offer_id"`
}

// OTA phases.
var OtaPhases = []string{
	"offered", "downloading", "verifying", "installing", "reboot_pending", "confirming",
	"succeeded", "failed", "rolled_back", "deferred", "cancelled",
}

// OtaState reports an update's progress.
type OtaState struct {
	OfferID   string  `json:"offer_id,omitempty"`
	Phase     string  `json:"phase"`
	Progress  float64 `json:"progress,omitempty"`
	Slot      string  `json:"slot,omitempty"`
	ErrorCode string  `json:"error_code,omitempty"`
	// Error is why it failed, in words (at most 300 characters).
	Error string `json:"error,omitempty"`
}

// Payloads maps each message type to a new value of its payload type.
var Payloads = map[string]func() any{
	TypeChallenge:             func() any { return new(Challenge) },
	TypeHello:                 func() any { return new(Hello) },
	TypeWelcome:               func() any { return new(Welcome) },
	TypeAccessToken:           func() any { return new(AccessToken) },
	TypeGoaway:                func() any { return new(Goaway) },
	TypeError:                 func() any { return new(Error) },
	TypePairingCode:           func() any { return new(PairingCode) },
	TypePairingCodeRequest:    func() any { return new(PairingCodeRequest) },
	TypeClaimed:               func() any { return new(Claimed) },
	TypeClaimRejected:         func() any { return new(ClaimRejected) },
	TypeReleased:              func() any { return new(Released) },
	TypeManifestAvailable:     func() any { return new(ManifestAvailable) },
	TypeManifestApplied:       func() any { return new(ManifestAppliedReport) },
	TypeHomePreferencesSet:    func() any { return new(HomePreferencesSet) },
	TypeHomePreferencesResult: func() any { return new(HomePreferencesResult) },
	TypeCommand:               func() any { return new(Command) },
	TypeCommandResult:         func() any { return new(CommandResult) },
	TypeStatus:                func() any { return new(Status) },
	TypeMetrics:               func() any { return new(Metrics) },
	TypeEvent:                 func() any { return new(Event) },
	TypePopBatch:              func() any { return new(PopBatch) },
	TypePopAck:                func() any { return new(PopAck) },
	TypeOtaOffer:              func() any { return new(OtaOffer) },
	TypeOtaCancel:             func() any { return new(OtaCancel) },
	TypeOtaState:              func() any { return new(OtaState) },
}
