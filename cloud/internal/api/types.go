package api

import (
	"encoding/json"
	"time"

	"github.com/nexiq/signage/protocol/devicewire"
)

// The API's resources: the contract both apps are generated from.

// ── Identity ─────────────────────────────────────────────────────────

// LoginRequest signs an account in on the host the request is made to.
type LoginRequest struct {
	Email    string `json:"email" maxLength:"254" doc:"The account's email address." example:"owner@acme.test"`
	Password string `json:"password" maxLength:"1024" doc:"The account's password."`
}

// LoginResult is a finished sign-in, or the second-factor step it needs.
type LoginResult struct {
	Status string `json:"status" enum:"signed_in,mfa_required,mfa_enrollment_required" doc:"signed_in: session is set. mfa_required: send a code with the challenge to POST /v1/auth/mfa. mfa_enrollment_required: set up an authenticator (POST /v1/auth/mfa/enroll) first."`
	// Challenge continues a sign-in that needs a second factor.
	Challenge string       `json:"challenge,omitempty" doc:"Continues the sign-in; valid for 10 minutes and 5 wrong codes."`
	Session   *SessionInfo `json:"session,omitempty"`
	// RecoveryCodes are shown once, after setting up an authenticator.
	RecoveryCodes []string `json:"recovery_codes,omitempty" doc:"Single-use codes for when the authenticator is lost. Shown once."`
}

// SessionInfo describes a new session.
type SessionInfo struct {
	Token        string        `json:"token,omitempty" doc:"Mobile only: send as 'Authorization: Bearer <token>' to api.<domain>. Browsers get a cookie instead."`
	Scope        string        `json:"scope" enum:"platform,account,org" doc:"platform: the console. account: pick an organization next. org: act in org."`
	ExpiresAt    string        `json:"expires_at" format:"date-time" doc:"The latest the session can last; it ends sooner when unused."`
	User         AccountUser   `json:"user"`
	Org          *Organization `json:"org,omitempty"`
	Role         string        `json:"role,omitempty" enum:"owner,admin,publisher,editor,viewer"`
	PlatformRole string        `json:"platform_role,omitempty" enum:"platform_admin,platform_support"`
}

// AccountUser is an account as its owner sees it.
type AccountUser struct {
	ID            string `json:"id"`
	Email         string `json:"email"`
	Name          string `json:"name"`
	EmailVerified bool   `json:"email_verified"`
	MFAEnabled    bool   `json:"mfa_enabled"`
}

// MFAVerifyRequest proves the second factor of a sign-in: an authenticator
// code, or one recovery code.
type MFAVerifyRequest struct {
	Challenge    string `json:"challenge" maxLength:"128"`
	Code         string `json:"code,omitempty" maxLength:"16" doc:"The six-digit code from the authenticator app."`
	RecoveryCode string `json:"recovery_code,omitempty" maxLength:"32"`
}

// ChallengeRequest names a pending sign-in.
type ChallengeRequest struct {
	Challenge string `json:"challenge" maxLength:"128"`
}

// MFAEnrollment is a new authenticator secret to add to an app.
type MFAEnrollment struct {
	Secret     string `json:"secret" doc:"Type this into the authenticator app, or scan otpauth_uri as a QR code."`
	OTPAuthURI string `json:"otpauth_uri"`
}

// MFAEnrollConfirm proves the authenticator was set up.
type MFAEnrollConfirm struct {
	Challenge string `json:"challenge" maxLength:"128"`
	Code      string `json:"code" maxLength:"16"`
}

// HandoffRedeem continues a sign-in on this host.
type HandoffRedeem struct {
	Code string `json:"code" maxLength:"128"`
}

// Organization is a tenant.
type Organization struct {
	ID          string         `json:"id"`
	Name        string         `json:"name"`
	Slug        string         `json:"slug"`
	Status      string         `json:"status" enum:"active,suspended"`
	MFARequired bool           `json:"mfa_required"`
	Billing     BillingSummary `json:"billing"`
}

// Workspace groups screens and content inside an organization.
type Workspace struct {
	ID        string `json:"id"`
	OrgID     string `json:"org_id"`
	Name      string `json:"name"`
	CreatedAt string `json:"created_at" format:"date-time"`
}

// SupportInfo marks a staff member's support session.
type SupportInfo struct {
	ID        string `json:"id"`
	Reason    string `json:"reason"`
	ExpiresAt string `json:"expires_at" format:"date-time"`
}

// Me is the signed-in account and where it acts.
type Me struct {
	ID            string        `json:"id"`
	Email         string        `json:"email"`
	Name          string        `json:"name"`
	Scope         string        `json:"scope" enum:"platform,account,org"`
	Role          string        `json:"role,omitempty" enum:"owner,admin,publisher,editor,viewer,platform_admin,platform_support" doc:"The role in the organization, or the platform role on the console."`
	PlatformRole  string        `json:"platform_role,omitempty" enum:"platform_admin,platform_support"`
	MFAEnabled    bool          `json:"mfa_enabled"`
	EmailVerified bool          `json:"email_verified"`
	Org           *Organization `json:"org,omitempty"`
	Support       *SupportInfo  `json:"support,omitempty" doc:"Set while a staff member acts through a support session."`
	Workspaces    []Workspace   `json:"workspaces" doc:"The workspaces this account may use."`
	WorkspaceIDs  []string      `json:"workspace_ids,omitempty" doc:"The membership's workspace scope; absent: every workspace."`
	Features      []string      `json:"features" doc:"Features the organization may use beyond the core: walls, mesh."`
}

// ── Devices ──────────────────────────────────────────────────────────

// Device is a screen.
type Device struct {
	ID           string         `json:"id"`
	Name         string         `json:"name"`
	Model        string         `json:"model"`
	Serial       string         `json:"serial,omitempty"`
	Status       string         `json:"status" enum:"unassigned,shipped,pairing,active,retired"`
	Online       bool           `json:"online" doc:"Whether it holds a live connection now."`
	LastSeen     *string        `json:"last_seen" format:"date-time" doc:"When it was last heard from."`
	WorkspaceID  *string        `json:"workspace_id"`
	PlaylistID   *string        `json:"playlist_id" doc:"The playlist it shows, unless a layout is set."`
	LayoutID     *string        `json:"layout_id" doc:"The layout it shows; takes precedence over playlist_id."`
	GroupID      *string        `json:"group_id"`
	Tags         []string       `json:"tags"`
	Capabilities []string       `json:"capabilities"`
	Telemetry    map[string]any `json:"telemetry" doc:"The latest values it reported (uptime_sec, storage_free_mb, …)."`
	CreatedAt    string         `json:"created_at" format:"date-time"`

	Board    string         `json:"board,omitempty" doc:"Its hardware, as it reported (rpi4_64, …)."`
	Versions map[string]any `json:"versions,omitempty" doc:"The software it runs (os, daemon, player, proto)."`
	// UpdateAvailable is set in lists only (GET /v1/devices/{id}/update has the detail).
	UpdateAvailable string `json:"update_available,omitempty" doc:"In lists: the newer OS version on the organization's channel, when there is one."`
	// The manifest: what the cloud has for it, and what it last applied.
	ManifestVersion          int64                        `json:"manifest_version" doc:"The version of its current manifest."`
	AppliedManifestVersion   int64                        `json:"applied_manifest_version" doc:"The manifest version it last reported applying."`
	ManifestStatus           string                       `json:"manifest_status,omitempty" enum:"applied,partial,failed" doc:"How that went: partial when some media could not be fetched."`
	CloneSuspectedAt         *string                      `json:"clone_suspected_at,omitempty" format:"date-time" doc:"Set when two units presented this screen's key: check the unit, then clear it."`
	SealingKey               string                       `json:"sealing_key,omitempty" doc:"What to seal Wi-Fi credentials to for POST /v1/devices/{id}/wifi: a P-256 key, base64 DER SPKI (protocol/wifi-seal.md). Absent on screens that can't change Wi-Fi through the cloud."`
	HomePreferences          *devicewire.HomePreferences  `json:"home_preferences,omitempty"`
	HomePreferencesVersion   *int64                       `json:"home_preferences_version,omitempty"`
	OutputAssignments        devicewire.OutputAssignments `json:"output_assignments,omitempty" doc:"Independent content assignments by physical HDMI port."`
	OutputAssignmentsVersion *int64                       `json:"output_assignments_version,omitempty"`
}

// WifiChange moves a screen to another network through the cloud. The
// password travels sealed to the screen, so the cloud can't read it.
type WifiChange struct {
	SSID   string `json:"ssid" minLength:"1" maxLength:"32" doc:"The network's name, for the audit log and the app; the screen uses the sealed one."`
	Sealed string `json:"sealed" minLength:"10" maxLength:"1024" pattern:"^v1\\.[A-Za-z0-9_-]+\\.[A-Za-z0-9_-]+\\.[A-Za-z0-9_-]+$" doc:"{ssid, psk, hidden} sealed to the screen's sealing_key (protocol/wifi-seal.md)."`
}

// DeviceListParams filter GET /v1/devices.
type DeviceListParams struct {
	PageParams
	WorkspaceID string `query:"workspace_id" maxLength:"128" doc:"Only screens in this workspace."`
	Online      string `query:"online" enum:"true,false" doc:"Only screens that are (or are not) connected."`
}

// ClaimRequest pairs a screen showing a pairing code into the caller's
// organization.
type ClaimRequest struct {
	PairingCode string `json:"pairing_code,omitempty" maxLength:"16" pattern:"^[A-Za-z0-9 -]*$" doc:"The code the screen shows (XXXX-XXXX). Case, dashes and spaces don't matter, and I, L and O read as 1, 1 and 0. Give this or claim_token."`
	ClaimToken  string `json:"claim_token,omitempty" maxLength:"128" pattern:"^[A-Za-z0-9_-]*$" doc:"The token from the claim link in the screen's QR code (its c parameter). Give this or pairing_code."`
	Name        string `json:"name,omitempty" maxLength:"120" doc:"What to call the screen."`
	WorkspaceID string `json:"workspace_id,omitempty" maxLength:"128" doc:"The workspace to put it in."`
}

// DevicePatch changes a screen. Absent fields are left alone; null clears.
type DevicePatch struct {
	Name              *string                                `json:"name,omitempty" minLength:"1" maxLength:"120"`
	WorkspaceID       Nullable[string]                       `json:"workspace_id,omitzero"`
	PlaylistID        Nullable[string]                       `json:"playlist_id,omitzero"`
	LayoutID          Nullable[string]                       `json:"layout_id,omitzero"`
	GroupID           Nullable[string]                       `json:"group_id,omitzero"`
	Tags              *[]string                              `json:"tags,omitempty" maxItems:"32"`
	HomePreferences   Nullable[devicewire.HomePreferences]   `json:"home_preferences,omitzero"`
	OutputAssignments Nullable[devicewire.OutputAssignments] `json:"output_assignments,omitzero" doc:"Replace the HDMI assignment map. Null restores legacy playback."`
}

// CommandCreate sends a screen one command. It waits for the screen when it
// is offline, until it expires.
type CommandCreate struct {
	Name string       `json:"name" enum:"reboot,boot_recovery,factory_reset,display_mode,display_power,identify,refresh,clear_cache,key" doc:"refresh re-fetches the screen's content; clear_cache drops its downloaded media; identify shows its name briefly; key is one press of the on-screen remote."`
	Args *CommandArgs `json:"args,omitempty"`
	// TTLSeconds bounds how long it waits for an offline screen.
	TTLSeconds int `json:"ttl_s,omitempty" minimum:"10" maximum:"86400" doc:"How long the command waits for an offline screen, in seconds (default 300)."`
}

// CommandArgs are a command's arguments.
type CommandArgs struct {
	Action  string `json:"action,omitempty" enum:"test,keep,revert,mirror,single"`
	Mode    string `json:"mode,omitempty" maxLength:"64"`
	TrialID string `json:"trial_id,omitempty" maxLength:"128"`
	Confirm string `json:"confirm,omitempty" enum:"erase-display"`
	On      *bool  `json:"on,omitempty" doc:"display_power: turn the display on (true) or off (false)."`
	Seconds int    `json:"seconds,omitempty" minimum:"1" maximum:"300" doc:"identify: how long to show the screen's name, in seconds."`
	Key     string `json:"key,omitempty" enum:"up,down,left,right,ok,back,home,settings" doc:"key: which remote button was pressed."`
	Output  string `json:"output,omitempty" maxLength:"31" pattern:"^HDMI-A-[1-9][0-9]*$" doc:"identify or key: a physical HDMI port. Omit for the primary display."`
}

// DeviceCommand is a command sent to a screen, and how it went.
type DeviceCommand struct {
	ID          string          `json:"id"`
	DeviceID    string          `json:"device_id"`
	Name        string          `json:"name"`
	Args        json.RawMessage `json:"args,omitempty"`
	Status      string          `json:"status" enum:"queued,sent,accepted,succeeded,failed,unsupported,expired" doc:"queued: waiting for the screen; sent: the screen has it; accepted: forwarded without execution receipt; succeeded: confirmed execution; or expired if it never answered in time."`
	Error       string          `json:"error,omitempty"`
	CreatedAt   time.Time       `json:"created_at"`
	ExpiresAt   time.Time       `json:"expires_at"`
	SentAt      *time.Time      `json:"sent_at,omitempty"`
	CompletedAt *time.Time      `json:"completed_at,omitempty"`
}

// ClaimIntentCreate mints a claim intent: the phone hands its token to a
// screen during setup, and the screen is claimed as it comes online.
type ClaimIntentCreate struct {
	WorkspaceID string `json:"workspace_id,omitempty" maxLength:"128" doc:"The workspace to put the screen in."`
	Name        string `json:"name,omitempty" maxLength:"120" doc:"What to call the screen."`
}

// ClaimIntentCreated is a new intent and its token, which is shown once.
type ClaimIntentCreated struct {
	ID        string    `json:"id"`
	Intent    string    `json:"intent" doc:"Give this to the screen (POST /v1/provision on its setup network). It is not shown again."`
	ExpiresAt time.Time `json:"expires_at"`
}

// ClaimIntent is where a claim intent stands.
type ClaimIntent struct {
	ID        string    `json:"id"`
	Status    string    `json:"status" enum:"pending,claimed,expired,rejected"`
	Reason    string    `json:"reason,omitempty" enum:"used,wrong_org,invalid" doc:"Why a screen could not use it (status rejected)."`
	Name      string    `json:"name,omitempty"`
	ExpiresAt time.Time `json:"expires_at"`
	Device    *Device   `json:"device,omitempty" doc:"The screen it claimed (status claimed)."`
}

// ── Inventory (master admin) ─────────────────────────────────────────

// InventoryDevice is a unit in the fleet inventory.
type InventoryDevice struct {
	Device
	OrgID        *string `json:"org_id" doc:"The organization it belongs to, if any."`
	RegisteredBy string  `json:"registered_by,omitempty"`
}

// RegisterRequest adds a unit to the inventory.
type RegisterRequest struct {
	Serial    string `json:"serial" minLength:"1" maxLength:"128"`
	Model     string `json:"model,omitempty" maxLength:"64"`
	PublicKey string `json:"public_key,omitempty" maxLength:"512" pattern:"^[A-Za-z0-9+/]*={0,2}$" doc:"The unit's public key (base64 DER), as nexiqd identity --json prints it at the factory. The unit's id derives from it, and with allowlist enrollment only registered keys may connect."`
}

// AssignRequest hands a unit to an organization.
type AssignRequest struct {
	OrgID       string `json:"org_id" minLength:"1" maxLength:"128"`
	WorkspaceID string `json:"workspace_id,omitempty" maxLength:"128"`
	Ship        bool   `json:"ship,omitempty" doc:"Mark it shipped: only this organization may then claim it."`
}

// ── Content ──────────────────────────────────────────────────────────

// PlaylistItem is one entry of a playlist.
type PlaylistItem struct {
	ID          string         `json:"id,omitempty" maxLength:"64"`
	AssetID     string         `json:"asset_id,omitempty" maxLength:"128" doc:"The media asset to show."`
	DurationSec float64        `json:"duration_sec,omitempty" minimum:"0" maximum:"86400" doc:"How long to show it."`
	Kind        string         `json:"kind,omitempty" enum:"image,video,layout"`
	Layout      map[string]any `json:"layout,omitempty" doc:"An inline layout (title, subtitle, …) for kind layout."`
}

// Playlist is an ordered list of content. Screens show what was last
// published, not the working copy an edit changes.
type Playlist struct {
	ID                    string         `json:"id"`
	Name                  string         `json:"name"`
	Status                string         `json:"status" enum:"draft,published" doc:"draft: never published, screens show nothing of it."`
	HasUnpublishedChanges bool           `json:"has_unpublished_changes" doc:"Published, and edited since: screens still show the published version."`
	PublishedAt           string         `json:"published_at,omitempty" format:"date-time"`
	Items                 []PlaylistItem `json:"items"`
	Version               int64          `json:"version" doc:"Changes with every edit; send it back as If-Match to make sure you change what you saw."`
	CreatedAt             string         `json:"created_at,omitempty" format:"date-time"`
	UpdatedAt             string         `json:"updated_at,omitempty" format:"date-time"`
}

// PlaylistCreate creates a playlist, as a draft.
type PlaylistCreate struct {
	Name  string         `json:"name" minLength:"1" maxLength:"200"`
	Items []PlaylistItem `json:"items,omitempty" maxItems:"500"`
}

// PlaylistPatch changes a playlist.
type PlaylistPatch struct {
	Name  *string         `json:"name,omitempty" minLength:"1" maxLength:"200"`
	Items *[]PlaylistItem `json:"items,omitempty" maxItems:"500"`
}

// MediaAsset is an image or video in the library.
type MediaAsset struct {
	ID     string  `json:"id"`
	Name   string  `json:"name"`
	Kind   string  `json:"kind" doc:"image or video."`
	Status string  `json:"status" enum:"uploading,importing,processing,ready,failed" doc:"uploading: the client is still sending it. importing: the cloud is fetching its URL. processing: being checked and converted for screens. ready: screens can show it. failed: see error."`
	Error  *string `json:"error,omitempty" doc:"Why it failed: unsupported_type, too_large, unreadable, infected, fetch_failed or internal."`
	URL    string  `json:"url" doc:"Where to view it. Once stored, a link that expires within the hour; until then, the address it is imported from."`
	// A JPEG preview, once processed; the link expires within the hour.
	ThumbnailURL string           `json:"thumbnail_url,omitempty"`
	Size         int64            `json:"size,omitempty" doc:"Bytes of the original."`
	ContentType  *string          `json:"content_type,omitempty"`
	Width        *int32           `json:"width,omitempty"`
	Height       *int32           `json:"height,omitempty"`
	DurationMs   *int64           `json:"duration_ms,omitempty" doc:"A video's length."`
	SHA256       *string          `json:"sha256,omitempty" doc:"The original's checksum, once stored."`
	Renditions   []MediaRendition `json:"renditions" doc:"The stored files: the original and what screens are sent."`
	Tags         []string         `json:"tags"`
	FolderID     *string          `json:"folder_id" doc:"Its folder; null at the top level."`
	Version      int64            `json:"version" doc:"Changes with every edit; send it back as If-Match to make sure you change what you saw."`
	CreatedAt    string           `json:"created_at,omitempty" format:"date-time"`
	UpdatedAt    string           `json:"updated_at,omitempty" format:"date-time"`
}

// MediaRendition is one stored file of a media asset.
type MediaRendition struct {
	Profile string `json:"profile" enum:"original,image,h264,hevc" doc:"original: as uploaded. image: what screens show of a picture. h264, hevc: what screens play of a video (H.264 for Pi 3, Zero 2 W and Pi 4; HEVC for Pi 5)."`
	Size    int64  `json:"size"`
	Width   *int32 `json:"width,omitempty"`
	Height  *int32 `json:"height,omitempty"`
}

// MediaCreate adds an asset from a URL, which the cloud fetches once and
// stores; screens never fetch the URL themselves.
type MediaCreate struct {
	Name     string   `json:"name" minLength:"1" maxLength:"200"`
	URL      string   `json:"url" minLength:"1" maxLength:"16000000" doc:"An http(s) address to import, or (from older app builds) the file as a data: URL."`
	Kind     string   `json:"kind,omitempty" enum:"image,video"`
	Size     int64    `json:"size,omitempty" minimum:"0"`
	Tags     []string `json:"tags,omitempty" maxItems:"32"`
	FolderID string   `json:"folder_id,omitempty" maxLength:"128"`
}

// MediaUploadCreate starts an upload straight to storage.
type MediaUploadCreate struct {
	Name        string   `json:"name" minLength:"1" maxLength:"200"`
	Size        int64    `json:"size" minimum:"1" maximum:"4294967296" doc:"Bytes; at most 4 GiB."`
	ContentType string   `json:"content_type" pattern:"^(image|video)/[a-z0-9.+-]+$" maxLength:"100" doc:"The file's type, e.g. video/mp4."`
	Tags        []string `json:"tags,omitempty" maxItems:"32"`
	FolderID    string   `json:"folder_id,omitempty" maxLength:"128"`
}

// MediaUpload is an upload in progress: PUT each part's bytes to its URL,
// keep the ETag each answers with, then complete the upload.
type MediaUpload struct {
	ID        string          `json:"id"`
	Media     MediaAsset      `json:"media"`
	PartSize  int64           `json:"part_size" doc:"Every part but the last is exactly this many bytes."`
	PartCount int32           `json:"part_count"`
	Parts     []UploadPartURL `json:"parts" doc:"Signed URLs for the first parts; ask for the rest as you go."`
	ExpiresAt string          `json:"expires_at" format:"date-time" doc:"Complete it before this, or it is dropped."`
}

// UploadPartURL is where to PUT one part.
type UploadPartURL struct {
	Number int32  `json:"number"`
	URL    string `json:"url" doc:"Valid for an hour."`
	Size   int64  `json:"size"`
}

// UploadPartsRequest asks for more part URLs, from and to inclusive (at most
// 100 at a time).
type UploadPartsRequest struct {
	From int32 `json:"from" minimum:"1" maximum:"10000"`
	To   int32 `json:"to" minimum:"1" maximum:"10000"`
}

// UploadParts are signed part URLs.
type UploadParts struct {
	Parts []UploadPartURL `json:"parts"`
}

// UploadComplete lists every part with the ETag storage answered.
type UploadComplete struct {
	Parts []CompletedPart `json:"parts" minItems:"1" maxItems:"10000"`
}

// CompletedPart is one uploaded part.
type CompletedPart struct {
	Number int32  `json:"number" minimum:"1" maximum:"10000"`
	ETag   string `json:"etag" minLength:"1" maxLength:"200"`
}

// MediaPatch renames, tags or files an asset.
type MediaPatch struct {
	Name     *string          `json:"name,omitempty" minLength:"1" maxLength:"200"`
	Tags     *[]string        `json:"tags,omitempty" maxItems:"32"`
	FolderID Nullable[string] `json:"folder_id,omitzero" doc:"null moves it to the top level."`
}

// Folder groups media.
type Folder struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Version   int64  `json:"version" doc:"Changes with every edit; send it back as If-Match to make sure you change what you saw."`
	CreatedAt string `json:"created_at,omitempty" format:"date-time"`
	UpdatedAt string `json:"updated_at,omitempty" format:"date-time"`
}

// FolderWrite creates or renames a folder.
type FolderWrite struct {
	Name string `json:"name" minLength:"1" maxLength:"120"`
}

// Zone is one region of a layout, in percent of the screen.
type Zone struct {
	ID              string  `json:"id" minLength:"1" maxLength:"64"`
	Name            string  `json:"name" maxLength:"120"`
	X               float64 `json:"x" minimum:"0" maximum:"100"`
	Y               float64 `json:"y" minimum:"0" maximum:"100"`
	W               float64 `json:"w" minimum:"0" maximum:"100"`
	H               float64 `json:"h" minimum:"0" maximum:"100"`
	ZoneType        string  `json:"zone_type,omitempty" enum:"content,widget"`
	FitMode         string  `json:"fit_mode,omitempty" enum:"contain,cover,fill"`
	PlaylistID      *string `json:"playlist_id,omitempty" nullable:"true" maxLength:"128"`
	MediaID         *string `json:"media_id,omitempty" nullable:"true" maxLength:"128"`
	WidgetID        *string `json:"widget_id,omitempty" nullable:"true" maxLength:"128"`
	BackgroundColor string  `json:"background_color,omitempty" maxLength:"32"`
	ZIndex          int     `json:"z_index,omitempty" minimum:"0" maximum:"1000"`
}

// Layout divides a screen into zones. Screens show what was last
// published, not the working copy an edit changes.
type Layout struct {
	ID                    string `json:"id"`
	Name                  string `json:"name"`
	Template              string `json:"template" doc:"fullscreen, split, lbar, pip, grid or custom."`
	Zones                 []Zone `json:"zones"`
	IsTemplate            bool   `json:"is_template" doc:"A built-in starting point: read-only; duplicate it to edit."`
	Status                string `json:"status" enum:"draft,published" doc:"draft: never published, screens show nothing of it."`
	HasUnpublishedChanges bool   `json:"has_unpublished_changes" doc:"Published, and edited since: screens still show the published version."`
	PublishedAt           string `json:"published_at,omitempty" format:"date-time"`
	Version               int64  `json:"version" doc:"Changes with every edit; send it back as If-Match to make sure you change what you saw."`
	CreatedAt             string `json:"created_at,omitempty" format:"date-time"`
	UpdatedAt             string `json:"updated_at,omitempty" format:"date-time"`
}

// LayoutCreate creates a layout.
type LayoutCreate struct {
	Name     string `json:"name" minLength:"1" maxLength:"200"`
	Template string `json:"template,omitempty" enum:"fullscreen,split,lbar,pip,grid,custom"`
	Zones    []Zone `json:"zones,omitempty" maxItems:"32"`
}

// LayoutPatch changes a layout.
type LayoutPatch struct {
	Name     *string `json:"name,omitempty" minLength:"1" maxLength:"200"`
	Template *string `json:"template,omitempty" enum:"fullscreen,split,lbar,pip,grid,custom"`
	Zones    *[]Zone `json:"zones,omitempty" maxItems:"32"`
}

// Widget is live content for a zone: a clock, the weather, a feed.
type Widget struct {
	ID        string         `json:"id"`
	Name      string         `json:"name"`
	Type      string         `json:"type" enum:"clock,weather,rss,text,webpage,menu"`
	Config    map[string]any `json:"config"`
	Version   int64          `json:"version" doc:"Changes with every edit; send it back as If-Match to make sure you change what you saw."`
	CreatedAt string         `json:"created_at,omitempty" format:"date-time"`
	UpdatedAt string         `json:"updated_at,omitempty" format:"date-time"`
}

// WidgetCreate creates a widget.
type WidgetCreate struct {
	Name   string         `json:"name" minLength:"1" maxLength:"200"`
	Type   string         `json:"type" enum:"clock,weather,rss,text,webpage,menu"`
	Config map[string]any `json:"config,omitempty"`
}

// WidgetPatch changes a widget.
type WidgetPatch struct {
	Name   *string         `json:"name,omitempty" minLength:"1" maxLength:"200"`
	Type   *string         `json:"type,omitempty" enum:"clock,weather,rss,text,webpage,menu"`
	Config *map[string]any `json:"config,omitempty"`
}

// Offer is a percent or an amount off one product.
type Offer struct {
	Label  string `json:"label" maxLength:"80" doc:"What the screen says, for example Lunch or 2 for 1."`
	Kind   string `json:"kind" enum:"percent,amount"`
	Amount int32  `json:"amount" minimum:"1" doc:"A percent (1–100) or minor units of the currency."`
}

// Product is something a menu can sell.
type Product struct {
	ID             string   `json:"id"`
	Name           string   `json:"name"`
	Description    string   `json:"description"`
	PriceCents     int64    `json:"price_cents"`
	Currency       string   `json:"currency"`
	CompareAtCents *int64   `json:"compare_at_cents,omitempty"`
	MediaID        *string  `json:"media_id,omitempty" doc:"A photo or video already in the library."`
	MotionID       *string  `json:"motion_id,omitempty" doc:"An optional second image or video from the library."`
	SoldOut        bool     `json:"sold_out"`
	Category       string   `json:"category,omitempty" maxLength:"40" doc:"A short group such as Burgers or Drinks. Empty means none."`
	Calories       *int32   `json:"calories,omitempty"`
	Allergens      []string `json:"allergens"`
	Offer          *Offer   `json:"offer,omitempty"`
	UpsellIDs      []string `json:"upsell_ids" doc:"Products suggested beside this one."`
	ExternalSource string   `json:"external_source,omitempty" doc:"shopify, when the product was imported."`
	Version        int64    `json:"version"`
	CreatedAt      string   `json:"created_at,omitempty" format:"date-time"`
	UpdatedAt      string   `json:"updated_at,omitempty" format:"date-time"`
}

// ProductCreate adds a product typed in by hand.
type ProductCreate struct {
	Name           string   `json:"name" minLength:"1" maxLength:"200"`
	Description    string   `json:"description,omitempty" maxLength:"4000"`
	PriceCents     int64    `json:"price_cents" minimum:"0"`
	Currency       string   `json:"currency,omitempty" minLength:"3" maxLength:"3"`
	CompareAtCents *int64   `json:"compare_at_cents,omitempty" minimum:"0"`
	MediaID        string   `json:"media_id,omitempty" maxLength:"128"`
	MotionID       string   `json:"motion_id,omitempty" maxLength:"128"`
	SoldOut        bool     `json:"sold_out,omitempty"`
	Category       string   `json:"category,omitempty" maxLength:"40" doc:"A short group such as Burgers or Drinks."`
	Calories       *int32   `json:"calories,omitempty" minimum:"0"`
	Allergens      []string `json:"allergens,omitempty" maxItems:"16"`
}

// ProductPatch changes a product. A sold-out or price change republishes
// every published menu that includes it.
type ProductPatch struct {
	Name           *string          `json:"name,omitempty" minLength:"1" maxLength:"200"`
	Description    *string          `json:"description,omitempty" maxLength:"4000"`
	PriceCents     *int64           `json:"price_cents,omitempty" minimum:"0"`
	Currency       *string          `json:"currency,omitempty" minLength:"3" maxLength:"3"`
	CompareAtCents Nullable[int64]  `json:"compare_at_cents,omitzero" minimum:"0"`
	MediaID        Nullable[string] `json:"media_id,omitzero" maxLength:"128"`
	MotionID       Nullable[string] `json:"motion_id,omitzero" maxLength:"128"`
	SoldOut        *bool            `json:"sold_out,omitempty"`
	Category       *string          `json:"category,omitempty" maxLength:"40"`
	Calories       Nullable[int32]  `json:"calories,omitzero" minimum:"0"`
	Allergens      *[]string        `json:"allergens,omitempty" maxItems:"16"`
}

// MenuItem is one product in a section.
type MenuItem struct {
	ID         string `json:"id,omitempty" maxLength:"64"`
	ProductID  string `json:"product_id" minLength:"1" maxLength:"128"`
	Name       string `json:"name,omitempty"`
	PriceCents int64  `json:"price_cents,omitempty"`
	Currency   string `json:"currency,omitempty"`
	SoldOut    bool   `json:"sold_out,omitempty"`
	Offer      *Offer `json:"offer,omitempty"`
}

// MenuSection is a heading and the products under it.
type MenuSection struct {
	ID    string     `json:"id,omitempty" maxLength:"64"`
	Name  string     `json:"name" minLength:"1" maxLength:"120"`
	Items []MenuItem `json:"items" maxItems:"200"`
}

// MenuStyle is how a screen draws the board and each product. Empty product
// fields use the preset, so an older menu still looks as it did.
type MenuStyle struct {
	Preset          string        `json:"preset,omitempty" enum:"list,deals,columns,cards" doc:"A starting arrangement. Product fields below override it."`
	Background      string        `json:"background,omitempty" doc:"Board colour, #RRGGBB."`
	Accent          string        `json:"accent,omitempty" doc:"Price chips, name banners and section bars, #RRGGBB."`
	Ink             string        `json:"ink,omitempty" doc:"Text colour, #RRGGBB."`
	Muted           string        `json:"muted,omitempty" doc:"Secondary text, #RRGGBB."`
	CardColor       string        `json:"card_color,omitempty" doc:"Product card colour when the card is filled, #RRGGBB."`
	Columns         int32         `json:"columns,omitempty" minimum:"1" maximum:"3"`
	Photo           string        `json:"photo,omitempty" enum:"left,top,circle,wide,none,cutout" doc:"Where the product photo sits. cutout hangs a transparent picture out of the card."`
	Price           string        `json:"price,omitempty" enum:"trailing,chip,banner,below" doc:"How the price is drawn."`
	NameStyle       string        `json:"name_style,omitempty" enum:"plain,banner,upper" doc:"How the product name is drawn."`
	Card            string        `json:"card,omitempty" enum:"plain,filled,outline" doc:"The product's own frame."`
	Radius          string        `json:"radius,omitempty" enum:"sharp,soft,round"`
	Density         string        `json:"density,omitempty" enum:"compact,regular,roomy"`
	Section         string        `json:"section,omitempty" enum:"text,bar,pill,none" doc:"How a section heading is drawn. none hides it."`
	Align           string        `json:"align,omitempty" enum:"start,center"`
	Weight          string        `json:"weight,omitempty" enum:"regular,medium,bold" doc:"How heavy the name and price are. Empty follows the look."`
	Pad             int32         `json:"pad,omitempty" minimum:"0" maximum:"120" doc:"Space around the board, in pixels at the reference size. 0 follows the look."`
	Gap             int32         `json:"gap,omitempty" minimum:"0" maximum:"80" doc:"Space between products. 0 follows the look."`
	NameSize        int32         `json:"name_size,omitempty" minimum:"0" maximum:"96" doc:"Product name size. 0 follows the look."`
	PriceSize       int32         `json:"price_size,omitempty" minimum:"0" maximum:"96" doc:"Price size. 0 follows the look."`
	BodySize        int32         `json:"body_size,omitempty" minimum:"0" maximum:"48" doc:"Description size. 0 follows the look."`
	Tracking        int32         `json:"tracking,omitempty" minimum:"-4" maximum:"16" doc:"Space between letters in the name."`
	ShowPhotos      *bool         `json:"show_photos,omitempty"`
	ShowDescription *bool         `json:"show_description,omitempty"`
	ShowNutrition   *bool         `json:"show_nutrition,omitempty"`
	Elements        []MenuElement `json:"elements,omitempty" maxItems:"24" doc:"A free board. When set, the screen draws these pieces instead of the list, and plays each piece's entrance."`
}

// MenuElement is one piece on a free board, placed as a percentage of the screen.
type MenuElement struct {
	ID          string       `json:"id" maxLength:"40"`
	Kind        string       `json:"kind" enum:"text,products,product,badge,bar,shape,image,line"`
	X           float64      `json:"x" minimum:"0" maximum:"100"`
	Y           float64      `json:"y" minimum:"0" maximum:"100"`
	W           float64      `json:"w" minimum:"4" maximum:"100"`
	H           float64      `json:"h" minimum:"4" maximum:"100"`
	Text        string       `json:"text,omitempty" maxLength:"120"`
	Size        int32        `json:"size,omitempty" minimum:"0" maximum:"120"`
	Color       string       `json:"color,omitempty" doc:"#RRGGBB. Empty uses the board accent or ink."`
	Enter       string       `json:"enter,omitempty" enum:"none,fade,rise,pop" doc:"How the piece arrives."`
	Delay       int32        `json:"delay,omitempty" minimum:"0" maximum:"4000" doc:"Wait before the entrance, in milliseconds."`
	Duration    int32        `json:"duration,omitempty" minimum:"0" maximum:"4000" doc:"How long the entrance takes, in milliseconds. 0 is the usual length."`
	Ease        string       `json:"ease,omitempty" enum:"linear,ease,ease-out" doc:"How the entrance moves. Empty eases out."`
	Photo       string       `json:"photo,omitempty" enum:"left,top,circle,wide,none,inside,cutout" doc:"This card's picture. Empty follows the board. inside sits the picture in the card."`
	Price       string       `json:"price,omitempty" enum:"trailing,chip,banner,below" doc:"This card's price. Empty follows the board."`
	NameStyle   string       `json:"name_style,omitempty" enum:"plain,banner,upper" doc:"This card's name. Empty follows the board."`
	Card        string       `json:"card,omitempty" enum:"plain,filled,outline" doc:"This card's frame. Empty follows the board."`
	ProductID   string       `json:"product_id,omitempty" maxLength:"128" doc:"The product a product card shows."`
	Parts       []CardPart   `json:"parts,omitempty" maxItems:"16" doc:"The layers inside a product card. Empty keeps the preset card."`
	Category    string       `json:"category,omitempty" maxLength:"40" doc:"When set on a products layer, only products in this category are drawn."`
	PageSize    int32        `json:"page_size,omitempty" minimum:"0" maximum:"12" doc:"How many products are on screen at once. 0 shows them all."`
	PageEvery   int32        `json:"page_every,omitempty" minimum:"0" maximum:"60" doc:"Seconds before the next page. 0 stays on the first page."`
	PageEnter   string       `json:"page_enter,omitempty" enum:"none,fade,slide" doc:"How the next page arrives. Empty fades."`
	Name        string       `json:"name,omitempty" maxLength:"40" doc:"A name in the layers list. Empty uses the words on the piece."`
	Hidden      bool         `json:"hidden,omitempty" doc:"When true the screen does not draw this piece."`
	Locked      bool         `json:"locked,omitempty" doc:"When true the designer will not move this piece."`
	Rotation    int32        `json:"rotation,omitempty" minimum:"-180" maximum:"180" doc:"Degrees clockwise. 0 is upright."`
	Opacity     int32        `json:"opacity,omitempty" minimum:"0" maximum:"100" doc:"0 to 100. Empty or 0 is fully opaque."`
	Radius      int32        `json:"radius,omitempty" minimum:"0" maximum:"200" doc:"Corner radius in pixels at the reference size."`
	Stroke      string       `json:"stroke,omitempty" doc:"Outline colour, #RRGGBB or #RRGGBBAA."`
	StrokeWidth int32        `json:"stroke_width,omitempty" minimum:"0" maximum:"40" doc:"Outline width in pixels at the reference size."`
	Weight      string       `json:"weight,omitempty" enum:"regular,medium,bold" doc:"How heavy the words are. Empty follows the look."`
	Align       string       `json:"align,omitempty" enum:"start,center" doc:"How the words sit. Empty is start."`
	Shape       string       `json:"shape,omitempty" enum:"rect,round,circle" doc:"The outline of a shape or picture on the board."`
	Fit         string       `json:"fit,omitempty" enum:"cover,contain"`
	Source      string       `json:"source,omitempty" enum:"product,media"`
	MediaID     string       `json:"media_id,omitempty" maxLength:"128" doc:"A picture from the library, for kind image."`
	FillTo      string       `json:"fill_to,omitempty" doc:"Gradient end, #RRGGBB or #RRGGBBAA. Empty is a solid color."`
	FillAngle   int32        `json:"fill_angle,omitempty" minimum:"0" maximum:"360" doc:"Gradient direction. 0 is left to right, 90 is top to bottom."`
	Shadow      *LayerShadow `json:"shadow,omitempty"`
}

// LayerShadow is a drop shadow on a board piece or card part. Omit the object
// when there is no shadow. A glow is offset 0 with a blur.
type LayerShadow struct {
	X     int32  `json:"x,omitempty" minimum:"-80" maximum:"80" doc:"Shadow offset X, pixels at the reference size."`
	Y     int32  `json:"y,omitempty" minimum:"-80" maximum:"80"`
	Blur  int32  `json:"blur,omitempty" minimum:"0" maximum:"24" doc:"Shadow blur, pixels at the reference size. Max 24."`
	Color string `json:"color,omitempty" doc:"#RRGGBB or #RRGGBBAA."`
}

// CardPart is one layer inside a product card, placed as a percentage of the card.
type CardPart struct {
	ID          string       `json:"id" maxLength:"40"`
	Kind        string       `json:"kind" enum:"shape,text,image"`
	X           float64      `json:"x" minimum:"0" maximum:"100"`
	Y           float64      `json:"y" minimum:"0" maximum:"100"`
	W           float64      `json:"w" minimum:"4" maximum:"100"`
	H           float64      `json:"h" minimum:"4" maximum:"100"`
	Shape       string       `json:"shape,omitempty" enum:"rect,round,circle" doc:"The outline a picture is clipped to."`
	Field       string       `json:"field,omitempty" enum:"name,price,description,text" doc:"Which product words to draw. text is the part's own line."`
	Text        string       `json:"text,omitempty" maxLength:"120"`
	Size        int32        `json:"size,omitempty" minimum:"0" maximum:"120"`
	Color       string       `json:"color,omitempty" doc:"#RRGGBB."`
	Align       string       `json:"align,omitempty" enum:"start,center"`
	Fit         string       `json:"fit,omitempty" enum:"cover,contain" doc:"How a picture fills the shape."`
	Source      string       `json:"source,omitempty" enum:"product,media" doc:"The product photo, or a file from the library. Empty clips nothing."`
	MediaID     string       `json:"media_id,omitempty" maxLength:"128" doc:"A picture already in the library."`
	Points      []CardPoint  `json:"points,omitempty" maxItems:"8" doc:"Corners of a free outline, as a percentage of the shape."`
	Fade        string       `json:"fade,omitempty" enum:"top,right,bottom,left" doc:"Which side of the fill fades out."`
	Angle       int32        `json:"angle,omitempty" minimum:"0" maximum:"360" doc:"Gradient angle in degrees. 0 uses the fade side."`
	End         string       `json:"end,omitempty" doc:"Second colour, #RRGGBB or #RRGGBBAA. Empty fades to clear."`
	Name        string       `json:"name,omitempty" maxLength:"40" doc:"A name in the layers list. Empty uses the kind."`
	Hidden      bool         `json:"hidden,omitempty" doc:"When true the screen does not draw this layer."`
	Locked      bool         `json:"locked,omitempty" doc:"When true the designer will not move this layer."`
	Rotation    int32        `json:"rotation,omitempty" minimum:"-180" maximum:"180" doc:"Degrees clockwise. 0 is upright."`
	Opacity     int32        `json:"opacity,omitempty" minimum:"0" maximum:"100" doc:"0 to 100. Empty or 0 is fully opaque."`
	Radius      int32        `json:"radius,omitempty" minimum:"0" maximum:"200" doc:"Corner radius in pixels at the reference size."`
	Stroke      string       `json:"stroke,omitempty" doc:"Outline colour, #RRGGBB or #RRGGBBAA."`
	StrokeWidth int32        `json:"stroke_width,omitempty" minimum:"0" maximum:"40" doc:"Outline width in pixels at the reference size."`
	Weight      string       `json:"weight,omitempty" enum:"regular,medium,bold" doc:"How heavy the words are. Empty follows the look."`
	FillTo      string       `json:"fill_to,omitempty" doc:"Gradient end, #RRGGBB or #RRGGBBAA. Empty is a solid color."`
	FillAngle   int32        `json:"fill_angle,omitempty" minimum:"0" maximum:"360" doc:"Gradient direction. 0 is left to right, 90 is top to bottom."`
	Shadow      *LayerShadow `json:"shadow,omitempty"`
}

// CardPoint is one corner of a free outline, as a percentage of its shape.
type CardPoint struct {
	X float64 `json:"x" minimum:"0" maximum:"100"`
	Y float64 `json:"y" minimum:"0" maximum:"100"`
}

// Menu is a versioned board. Screens show the last published copy.
type Menu struct {
	ID                    string        `json:"id"`
	Name                  string        `json:"name"`
	Status                string        `json:"status" enum:"draft,published"`
	HasUnpublishedChanges bool          `json:"has_unpublished_changes"`
	PublishedAt           string        `json:"published_at,omitempty" format:"date-time"`
	Style                 MenuStyle     `json:"style"`
	Sections              []MenuSection `json:"sections"`
	Version               int64         `json:"version"`
	CreatedAt             string        `json:"created_at,omitempty" format:"date-time"`
	UpdatedAt             string        `json:"updated_at,omitempty" format:"date-time"`
}

// MenuCreate makes a draft menu.
type MenuCreate struct {
	Name     string        `json:"name" minLength:"1" maxLength:"200"`
	Sections []MenuSection `json:"sections,omitempty" maxItems:"40"`
}

// MenuPatch changes the working copy. Screens keep the published one.
type MenuPatch struct {
	Name     *string        `json:"name,omitempty" minLength:"1" maxLength:"200"`
	Style    *MenuStyle     `json:"style,omitempty"`
	Sections *[]MenuSection `json:"sections,omitempty" maxItems:"40"`
}

// ShopifyConnection is a store the catalog can be filled from. The token
// is never returned.
type ShopifyConnection struct {
	Connected  bool   `json:"connected"`
	Domain     string `json:"domain,omitempty"`
	LastSyncAt string `json:"last_sync_at,omitempty" format:"date-time"`
}

// ShopifyConnect stores a shop domain and an Admin API token.
type ShopifyConnect struct {
	Domain string `json:"domain" minLength:"1" maxLength:"200" doc:"The shop, for example acme.myshopify.com."`
	Token  string `json:"token" minLength:"1" maxLength:"200"`
}

// ShopifySync is how many products a pull created or updated.
type ShopifySync struct {
	Created int `json:"created"`
	Updated int `json:"updated"`
}

// MenuCSVImport loads draft menu sections and products from a CSV file.
type MenuCSVImport struct {
	CSV      string `json:"csv" maxLength:"1048576" doc:"NEXIQ-style menu CSV (Category, Item Name, Price, …)."`
	Currency string `json:"currency,omitempty" minLength:"3" maxLength:"3" doc:"Currency for new/updated products when the sheet has no currency column."`
	DryRun   bool   `json:"dry_run,omitempty" doc:"When true, validate and return counts without writing."`
}

// MenuCSVRowError points at one invalid CSV line.
type MenuCSVRowError struct {
	Row     int    `json:"row"`
	Message string `json:"message"`
}

// MenuCSVImportResult is the outcome of import or dry-run.
type MenuCSVImportResult struct {
	OK              bool              `json:"ok"`
	DryRun          bool              `json:"dry_run"`
	Menu            *Menu             `json:"menu,omitempty"`
	Sections        int               `json:"sections"`
	ValidRows       int               `json:"valid_rows"`
	InvalidRows     int               `json:"invalid_rows"`
	ProductsCreated int               `json:"products_created"`
	ProductsUpdated int               `json:"products_updated"`
	Errors          []MenuCSVRowError `json:"errors,omitempty"`
}

// Approval asks a publisher to publish a playlist or layout, as it was
// when asked.
type Approval struct {
	ID              string `json:"id"`
	ResourceType    string `json:"resource_type" enum:"playlist,layout"`
	ResourceID      string `json:"resource_id"`
	ResourceName    string `json:"resource_name,omitempty"`
	ResourceVersion int64  `json:"resource_version" doc:"The version asked to be published. Approving publishes exactly that; if it has changed since, approving fails with changed_since_request."`
	Status          string `json:"status" enum:"pending,approved,rejected"`
	Requester       string `json:"requester" doc:"Who asked."`
	Reviewer        string `json:"reviewer,omitempty" doc:"Who decided."`
	Note            string `json:"note,omitempty" doc:"The requester's note."`
	ReviewNote      string `json:"review_note,omitempty" doc:"Why the reviewer decided as they did."`
	CreatedAt       string `json:"created_at,omitempty" format:"date-time"`
	UpdatedAt       string `json:"updated_at,omitempty" format:"date-time"`
	DecidedAt       string `json:"decided_at,omitempty" format:"date-time"`
	Version         int64  `json:"version"`
}

// ApprovalCreate asks for a review.
type ApprovalCreate struct {
	ResourceType string `json:"resource_type" enum:"playlist,layout"`
	ResourceID   string `json:"resource_id" minLength:"1" maxLength:"128"`
	Note         string `json:"note,omitempty" maxLength:"2000"`
}

// Decision explains an approval or a rejection.
type Decision struct {
	Note string `json:"note,omitempty" maxLength:"2000"`
}

// WallPanel is one screen of a video wall.
type WallPanel struct {
	Row      int     `json:"row" minimum:"0" maximum:"31"`
	Col      int     `json:"col" minimum:"0" maximum:"31"`
	DeviceID *string `json:"device_id" maxLength:"128" doc:"The screen in this position; null when empty."`
}

// Wall is a grid of screens showing one picture.
type Wall struct {
	ID        string      `json:"id"`
	Name      string      `json:"name"`
	Rows      int         `json:"rows"`
	Cols      int         `json:"cols"`
	BezelMM   float64     `json:"bezel_mm"`
	Panels    []WallPanel `json:"panels"`
	DeviceIDs []string    `json:"device_ids,omitempty" doc:"The screens on its panels."`
	Version   int64       `json:"version" doc:"Changes with every edit; send it back as If-Match to make sure you change what you saw."`
	CreatedAt string      `json:"created_at,omitempty" format:"date-time"`
	UpdatedAt string      `json:"updated_at,omitempty" format:"date-time"`
}

// WallCreate creates a wall.
type WallCreate struct {
	Name      string   `json:"name" minLength:"1" maxLength:"200"`
	Rows      int      `json:"rows" minimum:"1" maximum:"32"`
	Cols      int      `json:"cols" minimum:"1" maximum:"32"`
	BezelMM   float64  `json:"bezel_mm,omitempty" minimum:"0" maximum:"100"`
	DeviceIDs []string `json:"device_ids,omitempty" maxItems:"1024"`
}

// WallPatch changes a wall.
type WallPatch struct {
	Name      *string      `json:"name,omitempty" minLength:"1" maxLength:"200"`
	Rows      *int         `json:"rows,omitempty" minimum:"1" maximum:"32"`
	Cols      *int         `json:"cols,omitempty" minimum:"1" maximum:"32"`
	BezelMM   *float64     `json:"bezel_mm,omitempty" minimum:"0" maximum:"100"`
	Panels    *[]WallPanel `json:"panels,omitempty" maxItems:"1024"`
	DeviceIDs *[]string    `json:"device_ids,omitempty" maxItems:"1024"`
}

// Group is a named set of screens. A screen is in one group at most.
type Group struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	DeviceIDs []string `json:"device_ids" doc:"Its screens. Adding a screen here takes it out of any other group."`
	Version   int64    `json:"version" doc:"Changes with every edit; send it back as If-Match to make sure you change what you saw."`
	CreatedAt string   `json:"created_at,omitempty" format:"date-time"`
	UpdatedAt string   `json:"updated_at,omitempty" format:"date-time"`
}

// GroupCreate creates a group.
type GroupCreate struct {
	Name      string   `json:"name" minLength:"1" maxLength:"200"`
	DeviceIDs []string `json:"device_ids,omitempty" maxItems:"10000"`
}

// GroupPatch changes a group. Absent fields are left alone.
type GroupPatch struct {
	Name      *string   `json:"name,omitempty" minLength:"1" maxLength:"200"`
	DeviceIDs *[]string `json:"device_ids,omitempty" maxItems:"10000"`
}

// Schedule shows a playlist or layout on some days and hours.
type Schedule struct {
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	PlaylistID *string  `json:"playlist_id,omitempty" doc:"The published playlist to play (mutually exclusive with layout_id)."`
	LayoutID   *string  `json:"layout_id,omitempty" doc:"The published layout to show (mutually exclusive with playlist_id)."`
	DeviceIDs  []string `json:"device_ids"`
	GroupIDs   []string `json:"group_ids" doc:"Groups whose screens it also targets."`
	Days       []int    `json:"days" doc:"0 is Sunday."`
	Start      string   `json:"start" doc:"HH:MM, local time."`
	End        string   `json:"end" doc:"HH:MM, local time."`
	Timezone   string   `json:"timezone,omitempty" doc:"An IANA zone such as Europe/London."`
	Version    int64    `json:"version" doc:"Changes with every edit; send it back as If-Match to make sure you change what you saw."`
	CreatedAt  string   `json:"created_at,omitempty" format:"date-time"`
	UpdatedAt  string   `json:"updated_at,omitempty" format:"date-time"`
}

// ScheduleCreate creates a schedule.
type ScheduleCreate struct {
	Name       string   `json:"name" minLength:"1" maxLength:"200"`
	PlaylistID *string  `json:"playlist_id,omitempty" maxLength:"128"`
	LayoutID   *string  `json:"layout_id,omitempty" maxLength:"128"`
	DeviceIDs  []string `json:"device_ids,omitempty" maxItems:"10000"`
	GroupIDs   []string `json:"group_ids,omitempty" maxItems:"1000"`
	Days       []int    `json:"days" minItems:"1" maxItems:"7" uniqueItems:"true"`
	Start      string   `json:"start" pattern:"^([01][0-9]|2[0-3]):[0-5][0-9]$"`
	End        string   `json:"end" pattern:"^([01][0-9]|2[0-3]):[0-5][0-9]$"`
	Timezone   string   `json:"timezone,omitempty" maxLength:"64"`
}

// SchedulePatch changes a schedule. Absent fields are left alone.
type SchedulePatch struct {
	Name       *string   `json:"name,omitempty" minLength:"1" maxLength:"200"`
	PlaylistID *string   `json:"playlist_id,omitempty" maxLength:"128"`
	LayoutID   *string   `json:"layout_id,omitempty" maxLength:"128"`
	DeviceIDs  *[]string `json:"device_ids,omitempty" maxItems:"10000"`
	GroupIDs   *[]string `json:"group_ids,omitempty" maxItems:"1000"`
	Days       *[]int    `json:"days,omitempty" minItems:"1" maxItems:"7" uniqueItems:"true"`
	Start      *string   `json:"start,omitempty" pattern:"^([01][0-9]|2[0-3]):[0-5][0-9]$"`
	End        *string   `json:"end,omitempty" pattern:"^([01][0-9]|2[0-3]):[0-5][0-9]$"`
	Timezone   *string   `json:"timezone,omitempty" maxLength:"64"`
}

// ActivityEvent is one entry of the audit trail.
type ActivityEvent struct {
	ID     string `json:"id"`
	At     string `json:"at" format:"date-time"`
	Actor  string `json:"actor"`
	Action string `json:"action"`
	Target string `json:"target"`
	Detail string `json:"detail"`
}

// MeshServer is an on-premises server content can be mirrored to.
type MeshServer struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Role      string `json:"role" enum:"hub,site"`
	URL       string `json:"url"`
	Status    string `json:"status" enum:"online,offline,pending"`
	Consent   bool   `json:"consent" doc:"Whether an owner allowed content to flow to it."`
	Version   int64  `json:"version"`
	CreatedAt string `json:"created_at,omitempty" format:"date-time"`
	UpdatedAt string `json:"updated_at,omitempty" format:"date-time"`
}

// MeshServerCreate registers a server; consent starts off.
type MeshServerCreate struct {
	Name   string `json:"name" minLength:"1" maxLength:"200"`
	Role   string `json:"role" enum:"hub,site"`
	URL    string `json:"url,omitempty" maxLength:"2048"`
	Status string `json:"status,omitempty" enum:"online,offline,pending"`
}

// ConsentRequest grants or revokes consent.
type ConsentRequest struct {
	Grant bool `json:"grant"`
}

// ── Reports ──────────────────────────────────────────────────────────

// PlayEvent is one proof-of-play record.
type PlayEvent struct {
	ID          string  `json:"id"`
	DeviceID    string  `json:"device_id"`
	DeviceName  string  `json:"device_name,omitempty"`
	PlaylistID  string  `json:"playlist_id,omitempty"`
	ItemID      string  `json:"item_id,omitempty"`
	PlayedAt    string  `json:"played_at" format:"date-time"`
	DurationSec float64 `json:"duration_sec"`
}

// PlaysSummary totals proof of play.
type PlaysSummary struct {
	TotalPlays  int     `json:"total_plays"`
	Devices     int     `json:"devices"`
	CoveragePct float64 `json:"coverage_pct" doc:"Of the screens, the share that reported a play in the period, in percent."`
}

// PlaysReport is proof of play: what screens reported showing.
type PlaysReport struct {
	Plays   []PlayEvent  `json:"plays"`
	Summary PlaysSummary `json:"summary"`
}

// UptimeDevice is one screen's uptime over the report window.
type UptimeDevice struct {
	DeviceID      string  `json:"device_id"`
	Name          string  `json:"name"`
	Online        bool    `json:"online"`
	UptimePct     int     `json:"uptime_pct"`
	OnlineHours   float64 `json:"online_hours"`
	ExpectedHours float64 `json:"expected_hours"`
}

// UptimeReport is every screen's uptime over the last day.
type UptimeReport struct {
	Devices     []UptimeDevice `json:"devices"`
	WindowHours float64        `json:"window_hours"`
}
