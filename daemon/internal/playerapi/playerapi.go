// Package playerapi is the loopback API the TV player uses: a stream of
// server-sent events (the screen's state, what to play, commands), the
// cached assets, and the few things the player reports or asks (plays, its
// first frame, the first-run settings, power, updates). It listens on
// 127.0.0.1 only and has no route that touches the device's identity.
package playerapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"sync"
	"time"

	"github.com/nexiq/signage/daemon/internal/management"
	"github.com/nexiq/signage/protocol/devicewire"
)

// ErrCloudManagedName is returned when a claimed display tries to rename itself.
var (
	ErrCloudManagedName = errors.New("rename this display in the NEXIQ app")
	ErrCloudManagedHome = errors.New("Home preferences are managed by the organization")
	ErrHomeConflict     = errors.New("home preferences changed")
)

// SSE event names.
const (
	EventState   = "state"
	EventProgram = "program"
	// EventCommand carries a command for the player: identify, refresh,
	// display_power (Command).
	EventCommand = "command"
)

// Setup is the setup network, shown on the TV while it is up.
type Setup struct {
	SSID string `json:"ssid"`
	PSK  string `json:"psk"`
	PIN  string `json:"pin"`
	// URL is what the setup QR code carries (nexiq://setup?…).
	URL string `json:"url"`
}

// Pairing is the code and link an unclaimed screen shows.
type Pairing struct {
	Code      string    `json:"code"`
	ClaimURL  string    `json:"claim_url"`
	ExpiresAt time.Time `json:"expires_at"`
}

// State is everything the player shows around the content.
type State struct {
	DeviceID        string   `json:"device_id"`
	Name            string   `json:"name"`
	Claimed         bool     `json:"claimed"`
	Org             string   `json:"org,omitempty"`
	CloudOnline     bool     `json:"cloud_online"`
	NetworkSSID     string   `json:"network_ssid"`
	Setup           *Setup   `json:"setup,omitempty"`
	Pairing         *Pairing `json:"pairing,omitempty"`
	ClaimRejected   string   `json:"claim_rejected,omitempty"`
	Region          string   `json:"region"`
	Language        string   `json:"language"`
	Timezone        string   `json:"timezone,omitempty"`
	SetupComplete   bool     `json:"setup_complete"`
	Power           string   `json:"power"` // reboot | shutdown | recovery | factory-reset | ""
	CanBootRecovery bool     `json:"can_boot_recovery,omitempty"`
	CanFactoryReset bool     `json:"can_factory_reset,omitempty"`
	// PowerLow is the supply sagging now (the Pi firmware's under-voltage bit).
	PowerLow      bool       `json:"power_low,omitempty"`
	DisplayOn     bool       `json:"display_on"`
	IdentifyUntil *time.Time `json:"identify_until,omitempty"`
	IdentifyPort  string     `json:"identify_output,omitempty"`
	OTA           any        `json:"ota,omitempty"`
	// BLE is Bluetooth setup as the TV shows it; nil on hardware without it.
	BLE *BLE `json:"ble,omitempty"`
	// About is the box, for the TV's Settings > General > About.
	About *About `json:"about,omitempty"`
	// Home is how the TV's Home is set up (NEXIQ OS 1's Settings > Home).
	Home       *Home         `json:"home,omitempty"`
	Management *Management   `json:"management,omitempty"`
	LastUpdate *UpdateResult `json:"last_update,omitempty"`
}

// UpdateResult is the last completed update, separate from the active offer.
type UpdateResult struct {
	Phase      string    `json:"phase"`
	Version    string    `json:"version,omitempty"`
	FinishedAt time.Time `json:"finished_at"`
}

// Management exposes UI state, never an authorization bearer or PIN material.
type Management struct {
	Required bool `json:"required"`
	management.Status
	Challenge *management.Challenge `json:"challenge,omitempty"`
}

// Home is whether the remote's Home opens Home, and whether Home shows the
// Now playing card (the top shelf).
type Home struct {
	ShowHome     bool     `json:"show_home"`
	ShowTopShelf bool     `json:"show_top_shelf"`
	CloudManaged bool     `json:"cloud_managed,omitempty"`
	Tiles        []string `json:"tiles,omitempty"`
	Version      int64    `json:"version,omitempty"`
}

type HomeEdit struct {
	Version     int64                      `json:"version"`
	Preferences devicewire.HomePreferences `json:"preferences"`
}

// About is what the TV's About page lists. Empty fields are unknown.
type About struct {
	Model          string     `json:"model,omitempty"`
	OSVersion      string     `json:"os_version,omitempty"`
	DaemonVersion  string     `json:"daemon_version,omitempty"`
	PlayerVersion  string     `json:"player_version,omitempty"`
	UptimeSeconds  int64      `json:"uptime_seconds,omitempty"`
	StorageFreeMB  int64      `json:"storage_free_mb,omitempty"`
	StorageTotalMB int64      `json:"storage_total_mb,omitempty"`
	MemoryUsedMB   int64      `json:"memory_used_mb,omitempty"`
	MemoryTotalMB  int64      `json:"memory_total_mb,omitempty"`
	WiFi           *AboutWiFi `json:"wifi,omitempty"`
	// Bluetooth is the adapter's address; "" on a box without one.
	Bluetooth string `json:"bluetooth,omitempty"`
}

// AboutWiFi is the network the box is on.
type AboutWiFi struct {
	SSID   string `json:"ssid,omitempty"`
	Signal int    `json:"signal,omitempty"` // 0-100
	IP     string `json:"ip,omitempty"`
	MAC    string `json:"mac,omitempty"`
}

// BLE is what the TV shows about Bluetooth setup.
type BLE struct {
	// Phase: advertising (bring a phone close), connected, confirm (show
	// Code), authorized (the phone is setting the screen up), locked (too
	// many wrong codes; the manual way still works).
	Phase string `json:"phase"`
	// Code is the 4 digits to match on the phone, in confirm.
	Code string `json:"code,omitempty"`
	// Phone is what the connected phone calls itself.
	Phone string     `json:"phone,omitempty"`
	Until *time.Time `json:"until,omitempty"`
}

// Asset is an asset as the player fetches it: from the daemon's cache.
// Path is the cached file itself, once cached: the player's video engine
// (GStreamer) plays files, and the player runs on the same device.
type Asset struct {
	Kind   string `json:"kind"`
	Name   string `json:"name"`
	URL    string `json:"url"`
	Path   string `json:"path,omitempty"`
	Cached bool   `json:"cached"`
}

// Program is what to play now: a target and everything it needs.
type Program struct {
	ManifestVersion int64                                  `json:"manifest_version"`
	Target          devicewire.Target                      `json:"target"`
	Outputs         devicewire.OutputAssignments           `json:"outputs,omitempty"`
	ScheduleID      string                                 `json:"schedule_id,omitempty"`
	Until           *time.Time                             `json:"until,omitempty"`
	Playlists       map[string]devicewire.ManifestPlaylist `json:"playlists"`
	Layouts         map[string]devicewire.ManifestLayout   `json:"layouts"`
	Widgets         map[string]devicewire.ManifestWidget   `json:"widgets"`
	Assets          map[string]Asset                       `json:"assets"`
}

// Command is an EventCommand's payload.
type Command struct {
	Name string          `json:"name"`
	Args json.RawMessage `json:"args,omitempty"`
}

// SetupRequest is the TV's first-run settings.
type SetupRequest struct {
	Region   string `json:"region"`
	Language string `json:"language"`
	Name     string `json:"name"`
	Done     bool   `json:"done"`
	// ShowHome and ShowTopShelf change Home's preferences when present.
	ShowHome     *bool `json:"show_home,omitempty"`
	ShowTopShelf *bool `json:"show_top_shelf,omitempty"`
}

// Backend is the agent.
type Backend interface {
	State() State
	Program() Program
	Manifest() []byte
	// AssetFile is the cached file of the current manifest's asset id.
	AssetFile(id string) (string, bool)
	RecordPlays(events []devicewire.PlayEvent) error
	FirstFrame()
	ReportOutputs([]devicewire.OutputStatus)
	Setup(SetupRequest) error
	SaveHome(context.Context, HomeEdit) error
	Power(action string) error
	OTAChoice(download bool) error
	// EnterSetup raises the setup network again (someone at the screen asked).
	EnterSetup() error
	// Display turns the picture on or off. Sleep on the TV and the phone's
	// remote both use it; it is the same flag as the cloud's display_power.
	Display(on bool) error
}

type event struct {
	name string
	data []byte
}

// Server serves the player API and fans events out to its streams.
type Server struct {
	b         Backend
	keepalive time.Duration
	protected bool
	redact    bool

	mu   sync.Mutex
	subs map[chan event]struct{}
}

// New returns a server over b.
func New(b Backend) *Server {
	return &Server{b: b, keepalive: 15 * time.Second, subs: map[chan event]struct{}{}}
}

// NewProtected separates OS 1 management from the loopback content API. Only
// the private socket's kernel-checked handler can attach Authorized context.
func NewProtected(b Backend) *Server {
	s := New(b)
	s.protected = true
	s.redact = true
	return s
}

// NewSystem keeps the trusted shell's setup codes on its kernel-checked socket.
func NewSystem(b Backend) *Server { s := NewProtected(b); s.redact = false; return s }

func publicState(state State) State {
	state.Setup = nil
	state.Pairing = nil
	state.BLE = nil
	return state
}

func (s *Server) currentState() State {
	state := s.b.State()
	if s.redact {
		return publicState(state)
	}
	return state
}

func (s *Server) allowManagement(w http.ResponseWriter, r *http.Request) bool {
	if s.protected && !management.Authorized(r.Context()) {
		http.Error(w, "owner authorization required", http.StatusForbidden)
		return false
	}
	return true
}

// Publish sends an event to every stream. A stream too slow to keep up is
// ended; the player reconnects and gets the current state.
func (s *Server) Publish(name string, v any) {
	if s.redact && name == EventState {
		state, ok := v.(State)
		if !ok {
			return
		}
		v = publicState(state)
	}
	data, err := json.Marshal(v)
	if err != nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for ch := range s.subs {
		select {
		case ch <- event{name, data}:
		default:
			delete(s.subs, ch)
			close(ch)
		}
	}
}

// Streams is how many players are listening.
func (s *Server) Streams() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.subs)
}

var outputPort = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9-]{0,30}$`)

func validOutputs(outputs []devicewire.OutputStatus) bool {
	if len(outputs) > 16 {
		return false
	}
	seen := make(map[string]bool, len(outputs))
	primary := false
	for _, output := range outputs {
		if !outputPort.MatchString(output.Port) || seen[output.Port] || (primary && output.Primary) ||
			len(output.TrialID) > 128 || output.TrialSeconds < 0 || output.TrialSeconds > 15 || len(output.Modes) > 128 || len(output.ActiveMode) > 64 || (!output.Connected && output.ActiveMode != "") {
			return false
		}
		switch output.Playback {
		case "", "single", "mirrored", "independent":
		default:
			return false
		}
		switch output.TrialState {
		case "", "idle", "testing", "kept", "restored", "failed":
		default:
			return false
		}
		switch output.Worker {
		case "":
		case "starting", "presenting", "restarting":
			if output.ActiveMode == "" {
				return false
			}
		default:
			return false
		}
		for _, mode := range output.Modes {
			if mode == "" || len(mode) > 64 {
				return false
			}
		}
		seen[output.Port] = true
		primary = primary || output.Primary
	}
	return true
}

// Handler routes the API.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/player/events", s.events)
	mux.HandleFunc("GET /v1/player/program", func(w http.ResponseWriter, _ *http.Request) { writeJSON(w, s.b.Program()) })
	mux.HandleFunc("GET /v1/player/manifest", func(w http.ResponseWriter, _ *http.Request) {
		raw := s.b.Manifest()
		if raw == nil {
			http.Error(w, "no manifest yet", http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(raw)
	})
	mux.HandleFunc("GET /v1/player/assets/{id}", func(w http.ResponseWriter, r *http.Request) {
		path, ok := s.b.AssetFile(r.PathValue("id"))
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Cache-Control", "private, max-age=31536000, immutable")
		http.ServeFile(w, r, path) //nolint:gosec // G703: the path is the cache's own, named by a hash, never by the request
	})
	mux.HandleFunc("POST /v1/player/pop", s.pop)
	mux.HandleFunc("POST /v1/player/frame", func(w http.ResponseWriter, r *http.Request) {
		if s.protected && !management.Trusted(r.Context()) {
			http.Error(w, "Trusted system UI required.", http.StatusForbidden)
			return
		}
		s.b.FirstFrame()
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("POST /v1/player/outputs", func(w http.ResponseWriter, r *http.Request) {
		if !management.Trusted(r.Context()) {
			http.Error(w, "Trusted system UI required.", http.StatusForbidden)
			return
		}
		var outputs []devicewire.OutputStatus
		if !readJSON(w, r, &outputs, 32<<10) {
			return
		}
		if !validOutputs(outputs) {
			http.Error(w, "Invalid display inventory.", http.StatusBadRequest)
			return
		}
		s.b.ReportOutputs(outputs)
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("POST /v1/player/setup", func(w http.ResponseWriter, r *http.Request) {
		var body SetupRequest
		if !readJSON(w, r, &body, 4<<10) {
			return
		}
		if len(body.Name) > 120 || len(body.Region) > 8 || len(body.Language) > 16 {
			http.Error(w, "value too long", http.StatusBadRequest)
			return
		}
		firstRun := management.Trusted(r.Context()) && (!s.b.State().SetupComplete || !s.b.State().Claimed) && body.ShowHome == nil && body.ShowTopShelf == nil
		if !firstRun && !s.allowManagement(w, r) {
			return
		}
		if err := s.b.Setup(body); err != nil {
			if errors.Is(err, ErrCloudManagedName) || errors.Is(err, ErrCloudManagedHome) {
				http.Error(w, err.Error(), http.StatusConflict)
				return
			}
			http.Error(w, "could not save settings", http.StatusInternalServerError)
			return
		}
		writeJSON(w, map[string]bool{"ok": true})
	})
	mux.HandleFunc("POST /v1/player/home", func(w http.ResponseWriter, r *http.Request) {
		if !management.Authorized(r.Context()) {
			http.Error(w, "owner authorization required", http.StatusForbidden)
			return
		}
		var edit HomeEdit
		if !readJSON(w, r, &edit, 4<<10) {
			return
		}
		if edit.Version <= 0 || !edit.Preferences.Valid() {
			http.Error(w, "invalid Home preferences", http.StatusBadRequest)
			return
		}
		if err := s.b.SaveHome(r.Context(), edit); err != nil {
			if errors.Is(err, ErrHomeConflict) {
				http.Error(w, "Home preferences changed", http.StatusConflict)
			} else {
				http.Error(w, "cloud confirmation unavailable", http.StatusServiceUnavailable)
			}
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("POST /v1/player/network-setup", func(w http.ResponseWriter, r *http.Request) {
		firstRun := management.Trusted(r.Context()) && (!s.b.State().SetupComplete || !s.b.State().Claimed)
		if !firstRun && !s.allowManagement(w, r) {
			return
		}
		if err := s.b.EnterSetup(); err != nil {
			http.Error(w, err.Error(), http.StatusConflict)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("POST /v1/player/display", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			On *bool `json:"on"`
		}
		if !readJSON(w, r, &body, 1<<10) {
			return
		}
		if body.On == nil {
			http.Error(w, "on must be true or false", http.StatusBadRequest)
			return
		}
		if !*body.On && !s.allowManagement(w, r) {
			return
		}
		if err := s.b.Display(*body.On); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("POST /v1/player/power", func(w http.ResponseWriter, r *http.Request) {
		if !s.allowManagement(w, r) {
			return
		}
		var body struct {
			Action  string `json:"action"`
			Confirm string `json:"confirm"`
		}
		if !readJSON(w, r, &body, 1<<10) {
			return
		}
		switch body.Action {
		case "factory-reset":
			if !management.Authorized(r.Context()) {
				http.Error(w, "owner authorization required", http.StatusForbidden)
				return
			}
			if body.Confirm != "erase-display" || !s.b.State().CanFactoryReset {
				http.Error(w, "reset is unavailable or not confirmed", http.StatusConflict)
				return
			}
		case "recovery":
			// Recovery always needs owner authority, including on legacy
			// listeners that allow ordinary power actions.
			if !management.Authorized(r.Context()) {
				http.Error(w, "owner authorization required", http.StatusForbidden)
				return
			}
			if !s.b.State().CanBootRecovery {
				http.Error(w, "recovery is unavailable", http.StatusConflict)
				return
			}
		case "reboot", "shutdown":
		default:
			http.Error(w, "unknown power action", http.StatusBadRequest)
			return
		}
		if err := s.b.Power(body.Action); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("POST /v1/player/ota", func(w http.ResponseWriter, r *http.Request) {
		if !s.allowManagement(w, r) {
			return
		}
		var body struct {
			Download bool `json:"download"`
		}
		if !readJSON(w, r, &body, 1<<10) {
			return
		}
		if err := s.b.OTAChoice(body.Download); err != nil {
			http.Error(w, "could not save the choice", http.StatusInternalServerError)
			return
		}
		writeJSON(w, map[string]bool{"ok": true})
	})
	return mux
}

// MaxPlays is the most plays one POST /v1/player/pop may carry.
const MaxPlays = 200

var outcomes = []string{devicewire.PlayPlayed, devicewire.PlaySkipped, devicewire.PlayError}

func (s *Server) pop(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Events []devicewire.PlayEvent `json:"events"`
	}
	if !readJSON(w, r, &body, 256<<10) {
		return
	}
	if len(body.Events) > MaxPlays {
		http.Error(w, fmt.Sprintf("at most %d events at a time", MaxPlays), http.StatusRequestEntityTooLarge)
		return
	}
	for i, e := range body.Events {
		if msg := checkPlay(e); msg != "" {
			http.Error(w, fmt.Sprintf("event %d: %s", i, msg), http.StatusBadRequest)
			return
		}
	}
	if err := s.b.RecordPlays(body.Events); err != nil {
		http.Error(w, err.Error(), http.StatusInsufficientStorage)
		return
	}
	writeJSON(w, map[string]int{"accepted": len(body.Events)})
}

// checkPlay holds a play to what the protocol lets the cloud accept.
func checkPlay(e devicewire.PlayEvent) string {
	switch {
	case e.StartedAt.IsZero():
		return "started_at is required"
	case e.DurationMS < 0 || e.DurationMS > 24*60*60*1000:
		return "duration_ms must be 0 to 86400000"
	case !slices.Contains(outcomes, e.Outcome):
		return "outcome must be played, skipped or error"
	case e.AssetSHA256 != "" && !sha256Pattern.MatchString(e.AssetSHA256):
		return "asset_sha256 must be 64 lowercase hex digits"
	}
	for _, id := range []string{e.PlaylistID, e.ItemID, e.LayoutID, e.ZoneID, e.AssetID} {
		if len(id) > 128 {
			return "ids are at most 128 characters"
		}
	}
	return ""
}

var sha256Pattern = regexp.MustCompile(`^[0-9a-f]{64}$`)

func (s *Server) events(w http.ResponseWriter, r *http.Request) {
	rc := http.NewResponseController(w)
	_ = rc.SetWriteDeadline(time.Time{}) // a stream outlives the server's write timeout
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Accel-Buffering", "no")

	ch := make(chan event, 32)
	s.mu.Lock()
	s.subs[ch] = struct{}{}
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		if _, ok := s.subs[ch]; ok {
			delete(s.subs, ch)
			close(ch)
		}
		s.mu.Unlock()
	}()

	send := func(name string, data []byte) bool {
		if _, err := fmt.Fprintf(w, "event: %s\ndata: %s\n\n", name, data); err != nil {
			return false
		}
		return rc.Flush() == nil
	}
	for name, v := range map[string]any{EventState: s.currentState(), EventProgram: s.b.Program()} {
		data, _ := json.Marshal(v)
		if !send(name, data) {
			return
		}
	}
	tick := time.NewTicker(s.keepalive)
	defer tick.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case ev, ok := <-ch:
			if !ok || !send(ev.name, ev.data) {
				return
			}
		case <-tick.C:
			if _, err := fmt.Fprint(w, ": keepalive\n\n"); err != nil || rc.Flush() != nil {
				return
			}
		}
	}
}

func readJSON(w http.ResponseWriter, r *http.Request, dst any, limit int64) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, limit))
	if err := dec.Decode(dst); err != nil {
		status := http.StatusBadRequest
		var mbe *http.MaxBytesError
		if errors.As(err, &mbe) {
			status = http.StatusRequestEntityTooLarge
		}
		http.Error(w, "bad request", status)
		return false
	}
	return true
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}
