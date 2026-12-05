package devicewire

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"regexp"
	"time"
)

// Manifest is everything a device needs to play on its own: what to show by
// default, the schedules that override it, and the playlists, layouts,
// widgets and assets they name. Devices fetch it from GET
// /v1/device/manifest and keep the last one, so they play offline.
type Manifest struct {
	V           int                         `json:"v"`
	Version     int64                       `json:"version"`
	ETag        string                      `json:"etag"`
	GeneratedAt time.Time                   `json:"generated_at"`
	Device      ManifestDevice              `json:"device"`
	Default     Target                      `json:"default"`
	Outputs     OutputAssignments           `json:"outputs,omitempty"`
	Schedules   []Schedule                  `json:"schedules"`
	Playlists   map[string]ManifestPlaylist `json:"playlists"`
	Layouts     map[string]ManifestLayout   `json:"layouts"`
	Widgets     map[string]ManifestWidget   `json:"widgets"`
	Assets      map[string]ManifestAsset    `json:"assets"`
	Config      DeviceConfig                `json:"config"`
}

// ManifestDevice is the device the manifest is for.
type ManifestDevice struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Timezone string `json:"timezone,omitempty"`
}

// Target kinds.
const (
	TargetPlaylist = "playlist"
	TargetLayout   = "layout"
	TargetNone     = "none"
)

// Target is something to show: a playlist or a layout, by id.
type Target struct {
	Kind string `json:"kind"`
	Ref  string `json:"ref,omitempty"`
}

// OutputAssignments overrides the default program on named physical ports.
// A missing port keeps its legacy behavior. An explicit none keeps it idle.
type OutputAssignments map[string]Target

var hdmiPort = regexp.MustCompile(`^HDMI-A-[1-9][0-9]*$`)

func ValidHDMIPort(port string) bool { return len(port) <= 31 && hdmiPort.MatchString(port) }

func (o OutputAssignments) Valid() bool {
	if len(o) > 2 {
		return false
	}
	for port, target := range o {
		if !ValidHDMIPort(port) || len(target.Ref) > 128 {
			return false
		}
		switch target.Kind {
		case TargetNone:
			if target.Ref != "" {
				return false
			}
		case TargetPlaylist, TargetLayout:
			if target.Ref == "" {
				return false
			}
		default:
			return false
		}
	}
	return true
}

// Schedule scopes.
const (
	ScopeDevice = "device"
	ScopeGroup  = "group"
)

// Schedule shows Target on Days (0 = Sunday) from Start to End (HH:MM, End
// before Start runs past midnight), in Timezone or else the device's.
type Schedule struct {
	ID       string `json:"id"`
	Days     []int  `json:"days"`
	Start    string `json:"start"`
	End      string `json:"end"`
	Timezone string `json:"timezone,omitempty"`
	Target   Target `json:"target"`
	Scope    string `json:"scope"`
}

// ManifestPlaylist is a published playlist.
type ManifestPlaylist struct {
	Version int64          `json:"version"`
	Name    string         `json:"name"`
	Items   []PlaylistItem `json:"items"`
}

// PlaylistItem is one slide: an asset, or an inline slide (kind layout).
type PlaylistItem struct {
	ItemID     string         `json:"item_id"`
	Kind       string         `json:"kind"` // image | video | layout
	Asset      string         `json:"asset,omitempty"`
	Slide      map[string]any `json:"slide,omitempty"`
	DurationMS int64          `json:"duration_ms"`
}

// ManifestLayout is a published layout.
type ManifestLayout struct {
	Version  int64  `json:"version"`
	Name     string `json:"name"`
	Template string `json:"template"`
	Zones    []Zone `json:"zones"`
}

// Zone is a region of a layout, in percent of the screen.
type Zone struct {
	ID         string      `json:"id"`
	Name       string      `json:"name,omitempty"`
	X          float64     `json:"x"`
	Y          float64     `json:"y"`
	W          float64     `json:"w"`
	H          float64     `json:"h"`
	Z          int         `json:"z"`
	Fit        string      `json:"fit,omitempty"`
	Background string      `json:"background,omitempty"`
	Content    ZoneContent `json:"content"`
}

// Zone content kinds.
const (
	ContentPlaylist = "playlist"
	ContentMedia    = "media"
	ContentWidget   = "widget"
	ContentNone     = "none"
)

// ZoneContent is what a zone shows.
type ZoneContent struct {
	Kind string `json:"kind"`
	Ref  string `json:"ref,omitempty"`
}

// ManifestWidget is a widget a zone shows.
type ManifestWidget struct {
	Name   string         `json:"name"`
	Type   string         `json:"type"`
	Config map[string]any `json:"config"`
}

// ManifestAsset is a media file: the rendition made for the device's board,
// named by its checksum. URL is then relative to the cloud the device
// connects to (/v1/device/assets/<sha256>), fetched with the access token,
// and answered with a redirect to a short-lived download link. SHA256 is
// null only for media from before P8 that the cloud has not imported yet,
// whose URL is absolute.
type ManifestAsset struct {
	Kind   string  `json:"kind"`
	Name   string  `json:"name"`
	URL    string  `json:"url"`
	Size   int64   `json:"size"`
	SHA256 *string `json:"sha256"`
}

// ContentETag is the manifest's etag: a hash of what it would make a device
// play, leaving out the version, the etag itself and when it was built, so
// an unchanged program keeps its etag.
func (m *Manifest) ContentETag() (string, error) {
	c := *m
	c.Version, c.ETag, c.GeneratedAt = 0, "", time.Time{}
	b, err := json.Marshal(c) // maps marshal with sorted keys: canonical enough
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(b)
	return `"` + hex.EncodeToString(sum[:16]) + `"`, nil
}
