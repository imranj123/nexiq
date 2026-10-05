package store

import (
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/nexiq/signage/cloud/internal/billing"
)

// Sentinel errors returned by the Postgres-backed stores.
var (
	ErrNotFound   = errors.New("store: not found")
	ErrSlugTaken  = errors.New("store: organization slug already in use")
	ErrEmailTaken = errors.New("store: email already in use")
	// ErrInvalidReference means a request named an id (workspace, playlist,
	// layout, …) that does not exist in the caller's organization.
	ErrInvalidReference = errors.New("store: reference to an unknown or foreign id")
	// ErrSerialTaken: another unit has this serial.
	ErrSerialTaken = errors.New("store: a unit with this serial exists")
	// ErrUnknownPlan: no such plan, or an archived one where a current one
	// is needed.
	ErrUnknownPlan = errors.New("store: unknown plan")
	// ErrAlreadyMember: the account already belongs to the organization.
	ErrAlreadyMember = errors.New("store: already a member")
	// ErrLastOwner: the change would leave the organization without an owner.
	ErrLastOwner = errors.New("store: an organization keeps at least one owner")
	// ErrStaffMember: platform staff cannot join organizations, nor members
	// become staff.
	ErrStaffMember = errors.New("store: staff and organization members are separate accounts")
	// ErrWorkspaceInUse: screens still belong to the workspace.
	ErrWorkspaceInUse = errors.New("store: the workspace still has screens")
)

// Organization roles, from most to least privileged. These are the only
// values memberships.role accepts.
const (
	RoleOwner     = "owner"
	RoleAdmin     = "admin"
	RolePublisher = "publisher"
	RoleEditor    = "editor"
	RoleViewer    = "viewer"
)

// OrgRoles lists the organization roles, most privileged first.
var OrgRoles = []string{RoleOwner, RoleAdmin, RolePublisher, RoleEditor, RoleViewer}

// Platform staff roles (users.platform_role).
const (
	PlatformAdmin   = "platform_admin"
	PlatformSupport = "platform_support"
)

// Store is the PostgreSQL-backed control-plane store. A Store made by InTx
// runs every query in that transaction.
type Store struct {
	// pool is the platform pool: its connections carry app.scope=platform
	// and see every organization's rows.
	pool *pgxpool.Pool
	// tenant runs work for one organization, under row-level security
	// (inOrg). nil means pool does that work too, without the extra check.
	tenant *pgxpool.Pool
	db     dbtx
	tx     pgx.Tx
}

// New returns a Store. platform must be opened with db.Options{Platform:
// true}; tenant without it. tenant may be nil for tools that act across
// organizations anyway (nexiqctl).
func New(platform, tenant *pgxpool.Pool) *Store {
	return &Store{pool: platform, tenant: tenant, db: platform}
}

// Organization is a tenant. Its slug is the subdomain it is reached at.
type Organization struct {
	ID               string `json:"id"`
	Name             string `json:"name"`
	Slug             string `json:"slug"`
	Status           string `json:"status"`
	Plan             string `json:"plan"`
	MFARequired      bool   `json:"mfa_required"`
	SuspensionReason string `json:"suspension_reason,omitempty"`
	// Features are turned on for this organization beyond its plan's.
	Features  []string   `json:"features"`
	DeletedAt *time.Time `json:"deleted_at,omitempty"`
	CreatedAt time.Time  `json:"created_at"`
	UpdatedAt time.Time  `json:"updated_at"`
	// Entitlements are what it bought, copied from its plan.
	Entitlements Entitlements `json:"entitlements"`
	// Billing is its subscription's state.
	Billing OrgBilling `json:"billing"`
}

// Entitlements are an organization's limits and plan features. A nil limit
// is unlimited.
type Entitlements struct {
	DeviceLimit  *int     `json:"device_limit"`
	SeatLimit    *int     `json:"seat_limit"`
	StorageBytes *int64   `json:"storage_bytes"`
	Features     []string `json:"features"`
}

// OrgBilling is an organization's billing state: for self-serve plans a
// cache of its subscription at its provider, for manual ones what staff
// set.
type OrgBilling struct {
	Status string `json:"status"`
	// Provider is the provider its customer and subscription are at
	// (billing.Stripe, billing.PaymentsLK), or "".
	Provider          string     `json:"provider,omitempty"`
	CustomerID        string     `json:"customer_id,omitempty"`
	SubscriptionID    string     `json:"subscription_id,omitempty"`
	ItemID            string     `json:"item_id,omitempty"`
	TrialEndsAt       *time.Time `json:"trial_ends_at,omitempty"`
	CurrentPeriodEnd  *time.Time `json:"current_period_end,omitempty"`
	CancelAtPeriodEnd bool       `json:"cancel_at_period_end"`
	PastDueSince      *time.Time `json:"past_due_since,omitempty"`
	BilledQuantity    *int       `json:"billed_quantity,omitempty"`
	MRRCents          int64      `json:"mrr_cents"`
	Note              string     `json:"note,omitempty"`
	SyncedAt          *time.Time `json:"synced_at,omitempty"`
}

// Dunning is how far into dunning the organization is now.
func (o *Organization) Dunning(now time.Time) billing.Dunning {
	return billing.DunningAt(o.Billing.PastDueSince, now)
}

// EffectiveDeviceLimit is how many screens it may have now: its plan's
// limit, none until a card is on file (pending), and at most trialScreens
// during a trial. nil is unlimited.
func (o *Organization) EffectiveDeviceLimit(trialScreens int) *int {
	limit := o.Entitlements.DeviceLimit
	switch o.Billing.Status {
	case billing.StatusPending:
		zero := 0
		return &zero
	case billing.StatusTrialing:
		if limit == nil || *limit > trialScreens {
			n := trialScreens
			return &n
		}
	}
	return limit
}

// Usable reports whether members may sign in to and act in the organization.
func (o *Organization) Usable() bool { return o.Status == "active" && o.DeletedAt == nil }

// Workspace is a subdivision of an organization.
type Workspace struct {
	ID        string    `json:"id"`
	OrgID     string    `json:"org_id"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
}

// User is a global account: a member of organizations, or platform staff
// (PlatformRole set), never both.
type User struct {
	ID                string     `json:"id"`
	Email             string     `json:"email"`
	PasswordHash      string     `json:"-"`
	Name              string     `json:"name"`
	Status            string     `json:"status"`
	PlatformRole      string     `json:"platform_role,omitempty"`
	EmailVerifiedAt   *time.Time `json:"email_verified_at,omitempty"`
	MFASecret         string     `json:"-"` // sealed with the data key
	MFAEnabledAt      *time.Time `json:"mfa_enabled_at,omitempty"`
	PasswordChangedAt time.Time  `json:"password_changed_at"`
	LastLoginAt       *time.Time `json:"last_login_at,omitempty"`
	CreatedAt         time.Time  `json:"created_at"`
}

// IsStaff reports whether u is platform staff.
func (u *User) IsStaff() bool { return u.PlatformRole != "" }

// MFAEnabled reports whether u has a confirmed second factor.
func (u *User) MFAEnabled() bool { return u.MFAEnabledAt != nil }

// Membership grants a user a role in an organization, optionally limited to
// some of its workspaces (nil: all of them).
type Membership struct {
	OrgID        string    `json:"org_id"`
	UserID       string    `json:"user_id"`
	Role         string    `json:"role"`
	WorkspaceIDs []string  `json:"workspace_ids,omitempty"`
	CreatedAt    time.Time `json:"created_at"`
}
