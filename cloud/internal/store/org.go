package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/nexiq/signage/cloud/internal/billing"
	"github.com/nexiq/signage/cloud/internal/ids"
)

const uniqueViolation = "23505"

const orgColumns = `id, name, slug, status, plan, mfa_required, suspension_reason, deleted_at, created_at, updated_at, features,
	device_limit, seat_limit, storage_quota_bytes, plan_features,
	billing_status, billing_provider, billing_customer_id, billing_subscription_id, billing_item_id, trial_ends_at,
	current_period_end,
	cancel_at_period_end, past_due_since, billed_quantity, mrr_cents, billing_note, billing_synced_at`

// scanOrg reads orgColumns, then extra.
func scanOrg(row rowScanner, extra ...any) (*Organization, error) {
	o := &Organization{}
	var reason, provider, customer, sub, item *string
	b := &o.Billing
	dest := []any{
		&o.ID, &o.Name, &o.Slug, &o.Status, &o.Plan, &o.MFARequired, &reason, &o.DeletedAt,
		&o.CreatedAt, &o.UpdatedAt, &o.Features,
		&o.Entitlements.DeviceLimit, &o.Entitlements.SeatLimit, &o.Entitlements.StorageBytes, &o.Entitlements.Features,
		&b.Status, &provider, &customer, &sub, &item, &b.TrialEndsAt, &b.CurrentPeriodEnd,
		&b.CancelAtPeriodEnd, &b.PastDueSince, &b.BilledQuantity, &b.MRRCents, &b.Note, &b.SyncedAt,
	}
	err := row.Scan(append(dest, extra...)...)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	o.SuspensionReason = deref(reason)
	b.Provider, b.CustomerID, b.SubscriptionID, b.ItemID = deref(provider), deref(customer), deref(sub), deref(item)
	return o, nil
}

func slugError(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == uniqueViolation {
		return ErrSlugTaken
	}
	return err
}

// CreateOrg inserts an organization on the standard plan and returns it.
func (s *Store) CreateOrg(ctx context.Context, name, slug string) (*Organization, error) {
	return s.CreateOrgWithPlan(ctx, name, slug, "standard")
}

// CreateOrgWithPlan inserts an organization on plan, with the plan's
// entitlements. It fails with ErrUnknownPlan for a plan that does not exist
// or is archived.
func (s *Store) CreateOrgWithPlan(ctx context.Context, name, slug, plan string) (*Organization, error) {
	return s.CreateOrgWith(ctx, NewOrg{Name: name, Slug: slug, Plan: plan})
}

// NewOrg describes an organization to create.
type NewOrg struct {
	Name, Slug, Plan string
	// BillingStatus defaults to none (not billed by the system).
	BillingStatus string
	TrialEndsAt   *time.Time
}

// CreateOrgWith inserts an organization with its plan's entitlements.
func (s *Store) CreateOrgWith(ctx context.Context, n NewOrg) (*Organization, error) {
	status := n.BillingStatus
	if status == "" {
		status = billing.StatusNone
	}
	o, err := scanOrg(s.db.QueryRow(ctx,
		`INSERT INTO organizations (id, name, slug, plan, device_limit, seat_limit, storage_quota_bytes, plan_features,
		                            billing_status, trial_ends_at)
		 SELECT $1, $2, $3, p.id, p.device_limit, p.seat_limit, p.storage_bytes, p.features, $5, $6
		   FROM plans p WHERE p.id = $4 AND p.archived_at IS NULL
		 RETURNING `+orgColumns,
		ids.New("org"), n.Name, n.Slug, n.Plan, status, n.TrialEndsAt))
	if errors.Is(err, ErrNotFound) {
		return nil, ErrUnknownPlan
	}
	return o, slugError(err)
}

// OrgBySlug looks an organization up by the slug it is reached at, deleted
// ones included (callers check Usable).
func (s *Store) OrgBySlug(ctx context.Context, slug string) (*Organization, error) {
	return scanOrg(s.db.QueryRow(ctx, `SELECT `+orgColumns+` FROM organizations WHERE slug = $1`, slug))
}

// OrgByID looks an organization up by id.
func (s *Store) OrgByID(ctx context.Context, id string) (*Organization, error) {
	return scanOrg(s.db.QueryRow(ctx, `SELECT `+orgColumns+` FROM organizations WHERE id = $1`, id))
}

// OrgByFormerSlug returns the organization that used to be reached at slug.
func (s *Store) OrgByFormerSlug(ctx context.Context, slug string) (*Organization, error) {
	return scanOrg(s.db.QueryRow(ctx,
		`SELECT `+prefixed("o.", orgColumns)+` FROM slug_history h JOIN organizations o ON o.id = h.org_id
		 WHERE h.slug = $1`, slug))
}

// SlugAvailable reports whether no organization uses slug now or used it
// before, and no signup waiting for its email reserved it.
func (s *Store) SlugAvailable(ctx context.Context, slug string) (bool, error) {
	var taken bool
	err := s.db.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM organizations WHERE slug = $1)
		     OR EXISTS (SELECT 1 FROM slug_history WHERE slug = $1)
		     OR EXISTS (SELECT 1 FROM signups WHERE slug = $1 AND expires_at > now())`, slug).Scan(&taken)
	return !taken, err
}

// RenameOrg changes an organization's display name.
func (s *Store) RenameOrg(ctx context.Context, id, name string) (*Organization, error) {
	return scanOrg(s.db.QueryRow(ctx,
		`UPDATE organizations SET name = $2, updated_at = now() WHERE id = $1 RETURNING `+orgColumns, id, name))
}

// ChangeSlug moves an organization to a new slug. The old one stays reserved
// for it, so links and bookmarks keep working through a redirect; taking
// back one of its own old slugs is allowed.
func (s *Store) ChangeSlug(ctx context.Context, id, slug string) (*Organization, error) {
	var out *Organization
	err := s.InTx(ctx, func(tx *Store) error {
		cur, err := scanOrg(tx.db.QueryRow(ctx,
			`SELECT `+orgColumns+` FROM organizations WHERE id = $1 FOR UPDATE`, id))
		if err != nil {
			return err
		}
		if cur.Slug == slug {
			out = cur
			return nil
		}
		if _, err := tx.db.Exec(ctx, `DELETE FROM slug_history WHERE slug = $1 AND org_id = $2`, slug, id); err != nil {
			return err
		}
		if _, err := tx.db.Exec(ctx,
			`INSERT INTO slug_history (slug, org_id) VALUES ($1, $2)`, cur.Slug, id); err != nil {
			return slugError(err)
		}
		out, err = scanOrg(tx.db.QueryRow(ctx,
			`UPDATE organizations SET slug = $2, updated_at = now() WHERE id = $1 RETURNING `+orgColumns, id, slug))
		return slugError(err)
	})
	return out, err
}

// SuspendOrg stops an organization's members from signing in or acting; its
// screens keep playing. reason is shown to them.
func (s *Store) SuspendOrg(ctx context.Context, id, reason string) (*Organization, error) {
	return scanOrg(s.db.QueryRow(ctx,
		`UPDATE organizations SET status = 'suspended', suspension_reason = $2, updated_at = now()
		 WHERE id = $1 RETURNING `+orgColumns, id, reason))
}

// ReactivateOrg lifts a suspension.
func (s *Store) ReactivateOrg(ctx context.Context, id string) (*Organization, error) {
	return scanOrg(s.db.QueryRow(ctx,
		`UPDATE organizations SET status = 'active', suspension_reason = NULL, updated_at = now()
		 WHERE id = $1 RETURNING `+orgColumns, id))
}

// DeleteOrg soft-deletes an organization: it disappears at once and is
// purged for good after the grace period, unless restored. Its sessions end.
func (s *Store) DeleteOrg(ctx context.Context, id string) (*Organization, error) {
	var out *Organization
	err := s.InTx(ctx, func(tx *Store) error {
		var err error
		out, err = scanOrg(tx.db.QueryRow(ctx,
			`UPDATE organizations SET deleted_at = coalesce(deleted_at, now()), updated_at = now()
			 WHERE id = $1 RETURNING `+orgColumns, id))
		if err != nil {
			return err
		}
		_, err = tx.db.Exec(ctx, `DELETE FROM sessions WHERE org_id = $1`, id)
		return err
	})
	return out, err
}

// RestoreOrg undoes DeleteOrg within the grace period.
func (s *Store) RestoreOrg(ctx context.Context, id string) (*Organization, error) {
	return scanOrg(s.db.QueryRow(ctx,
		`UPDATE organizations SET deleted_at = NULL, updated_at = now()
		 WHERE id = $1 AND deleted_at IS NOT NULL RETURNING `+orgColumns, id))
}

// PurgeDeletedOrgs removes organizations deleted more than grace ago, with
// everything they own. Screens they held return to inventory. It returns the
// purged organizations' ids.
func (s *Store) PurgeDeletedOrgs(ctx context.Context, grace time.Duration) ([]string, error) {
	var purged []string
	err := s.InTx(ctx, func(tx *Store) error {
		// The screens go back to inventory first, holding nothing of the
		// organization (a device outside one may reference none of its
		// content).
		if _, err := tx.db.Exec(ctx,
			`UPDATE devices SET
			   org_id = NULL, workspace_id = NULL, group_id = NULL, playlist_id = NULL, layout_id = NULL,
			   activated_at = NULL,
			   status = CASE WHEN status = $2 THEN status ELSE $3 END
			 WHERE org_id IN (SELECT id FROM organizations WHERE deleted_at < now() - make_interval(secs => $1))`,
			grace.Seconds(), DeviceRetired, DeviceUnassigned); err != nil {
			return err
		}
		rows, err := tx.db.Query(ctx,
			`DELETE FROM organizations WHERE deleted_at < now() - make_interval(secs => $1) RETURNING id`,
			grace.Seconds())
		if err != nil {
			return err
		}
		purged, err = pgx.CollectRows(rows, pgx.RowTo[string])
		return err
	})
	return purged, err
}

// SetOrgMFARequired makes a second factor mandatory (or not) for every
// member.
func (s *Store) SetOrgMFARequired(ctx context.Context, id string, required bool) (*Organization, error) {
	return scanOrg(s.db.QueryRow(ctx,
		`UPDATE organizations SET mfa_required = $2, updated_at = now() WHERE id = $1 RETURNING `+orgColumns,
		id, required))
}

// SetOrgFeatures sets the features turned on for an organization beyond its
// plan's.
func (s *Store) SetOrgFeatures(ctx context.Context, id string, features []string) (*Organization, error) {
	if features == nil {
		features = []string{}
	}
	return scanOrg(s.db.QueryRow(ctx,
		`UPDATE organizations SET features = $2, updated_at = now() WHERE id = $1 RETURNING `+orgColumns, id, features))
}

// SetOrgPlan moves an organization to plan and gives it that plan's
// entitlements, replacing any overrides: a plan change is a new deal. An
// archived plan is refused unless the organization is already on it.
func (s *Store) SetOrgPlan(ctx context.Context, id, plan string) (*Organization, error) {
	o, err := scanOrg(s.db.QueryRow(ctx,
		`UPDATE organizations o SET plan = p.id, device_limit = p.device_limit, seat_limit = p.seat_limit,
		   storage_quota_bytes = p.storage_bytes, plan_features = p.features, updated_at = now()
		  FROM plans p
		 WHERE o.id = $1 AND p.id = $2 AND (p.archived_at IS NULL OR o.plan = p.id)
		 RETURNING `+prefixed("o.", orgColumns), id, plan))
	if errors.Is(err, ErrNotFound) {
		if _, err := s.OrgByID(ctx, id); err != nil {
			return nil, err
		}
		return nil, ErrUnknownPlan
	}
	return o, err
}

// SetEntitlements overrides an organization's limits and plan features.
func (s *Store) SetEntitlements(ctx context.Context, id string, e Entitlements) (*Organization, error) {
	if e.Features == nil {
		e.Features = []string{}
	}
	return scanOrg(s.db.QueryRow(ctx,
		`UPDATE organizations SET device_limit = $2, seat_limit = $3, storage_quota_bytes = $4, plan_features = $5,
		   updated_at = now()
		 WHERE id = $1 RETURNING `+orgColumns, id, e.DeviceLimit, e.SeatLimit, e.StorageBytes, e.Features))
}

// OrgFilter narrows the platform's organization list.
type OrgFilter struct {
	// Query matches the name or slug, case-insensitively.
	Query string
	// Status is "active", "suspended" or "deleted"; empty lists every
	// organization that is not deleted.
	Status string
}

// OrgUsage is what an organization holds.
type OrgUsage struct {
	Members       int `json:"members"`
	Workspaces    int `json:"workspaces"`
	Devices       int `json:"devices"`
	OnlineDevices int `json:"online_devices"`
}

// OrgUsage counts an organization's members, workspaces and screens.
func (s *Store) OrgUsage(ctx context.Context, id string) (OrgUsage, error) {
	var u OrgUsage
	err := s.db.QueryRow(ctx,
		`SELECT (SELECT count(*) FROM memberships WHERE org_id = $1),
		        (SELECT count(*) FROM workspaces WHERE org_id = $1),
		        (SELECT count(*) FROM devices WHERE org_id = $1),
		        (SELECT count(*) FROM devices WHERE org_id = $1 AND device_online(id))`, id,
	).Scan(&u.Members, &u.Workspaces, &u.Devices, &u.OnlineDevices)
	return u, err
}

// PlatformStats are the numbers on the platform dashboard.
type PlatformStats struct {
	Organizations       int `json:"organizations"`
	ActiveOrganizations int `json:"active_organizations"`
	NewOrganizations30d int `json:"new_organizations_30d"`
	Accounts            int `json:"accounts"`
	Devices             int `json:"devices"`
	ClaimedDevices      int `json:"claimed_devices"`
	OnlineDevices       int `json:"online_devices"`
}

// PlatformStats counts across every organization.
func (s *Store) PlatformStats(ctx context.Context) (PlatformStats, error) {
	var p PlatformStats
	err := s.db.QueryRow(ctx,
		`SELECT (SELECT count(*) FROM organizations WHERE deleted_at IS NULL),
		        (SELECT count(*) FROM organizations WHERE deleted_at IS NULL AND status = 'active'),
		        (SELECT count(*) FROM organizations WHERE deleted_at IS NULL AND created_at > now() - interval '30 days'),
		        (SELECT count(*) FROM users WHERE platform_role IS NULL),
		        (SELECT count(*) FROM devices),
		        (SELECT count(*) FROM devices WHERE org_id IS NOT NULL),
		        (SELECT count(*) FROM devices WHERE device_online(id))`,
	).Scan(&p.Organizations, &p.ActiveOrganizations, &p.NewOrganizations30d, &p.Accounts,
		&p.Devices, &p.ClaimedDevices, &p.OnlineDevices)
	return p, err
}

// createWorkspace inserts a workspace under an organization.
func (s *Store) createWorkspace(ctx context.Context, orgID, name string) (*Workspace, error) {
	ws := &Workspace{ID: ids.New("ws"), OrgID: orgID, Name: name}
	err := s.db.QueryRow(ctx,
		`INSERT INTO workspaces (id, org_id, name) VALUES ($1, $2, $3) RETURNING created_at`,
		ws.ID, ws.OrgID, ws.Name,
	).Scan(&ws.CreatedAt)
	if err != nil {
		return nil, err
	}
	return ws, nil
}

// listWorkspaces returns the workspaces of exactly one organization.
func (s *Store) listWorkspaces(ctx context.Context, orgID string) ([]*Workspace, error) {
	rows, err := s.db.Query(ctx,
		`SELECT id, org_id, name, created_at FROM workspaces WHERE org_id = $1 ORDER BY name`,
		orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []*Workspace
	for rows.Next() {
		ws := &Workspace{}
		if err := rows.Scan(&ws.ID, &ws.OrgID, &ws.Name, &ws.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, ws)
	}
	return out, rows.Err()
}

// renameWorkspace renames one of the organization's workspaces.
func (s *Store) renameWorkspace(ctx context.Context, orgID, id, name string) (*Workspace, error) {
	ws := &Workspace{}
	err := s.db.QueryRow(ctx,
		`UPDATE workspaces SET name = $3 WHERE id = $2 AND org_id = $1
		 RETURNING id, org_id, name, created_at`, orgID, id, name,
	).Scan(&ws.ID, &ws.OrgID, &ws.Name, &ws.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return ws, err
}

// deleteWorkspace removes an empty workspace, and drops it from the
// workspace scope of every membership that names it. It refuses while
// screens still belong to it.
func (s *Store) deleteWorkspace(ctx context.Context, orgID, id string) error {
	return s.InTx(ctx, func(tx *Store) error {
		var inUse bool
		if err := tx.db.QueryRow(ctx,
			`SELECT EXISTS (SELECT 1 FROM devices WHERE org_id = $1 AND workspace_id = $2)`, orgID, id,
		).Scan(&inUse); err != nil {
			return err
		}
		if inUse {
			return ErrWorkspaceInUse
		}
		tag, err := tx.db.Exec(ctx, `DELETE FROM workspaces WHERE id = $2 AND org_id = $1`, orgID, id)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		// A scope that named only this workspace would widen to "every
		// workspace" if emptied to NULL; keep it an empty list instead.
		_, err = tx.db.Exec(ctx,
			`UPDATE memberships SET workspace_ids = array_remove(workspace_ids, $2), updated_at = now()
			 WHERE org_id = $1 AND $2 = ANY(workspace_ids)`, orgID, id)
		return err
	})
}

// workspacesExist reports whether every id is a workspace of the
// organization.
func (s *Store) workspacesExist(ctx context.Context, orgID string, ids []string) (bool, error) {
	var n int
	err := s.db.QueryRow(ctx,
		`SELECT count(DISTINCT id) FROM workspaces WHERE org_id = $1 AND id = ANY($2)`, orgID, ids).Scan(&n)
	return n == len(uniq(ids)), err
}

func uniq(in []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, v := range in {
		if !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	return out
}

// OrgBLE is an organization's Bluetooth settings.
type OrgBLE struct {
	// SealedBeaconKey is the beacon key, sealed with the data key.
	SealedBeaconKey string
	OwnerService    bool
}

// EnsureOrgBLE returns an organization's Bluetooth settings, keeping
// candidate (a freshly sealed key) as its beacon key if it has none yet.
func (s *Store) EnsureOrgBLE(ctx context.Context, orgID, candidate string) (*OrgBLE, error) {
	var b OrgBLE
	err := s.db.QueryRow(ctx,
		`UPDATE organizations SET ble_beacon_key = COALESCE(ble_beacon_key, $2)
		  WHERE id = $1 RETURNING ble_beacon_key, ble_owner_service`, orgID, candidate).Scan(&b.SealedBeaconKey, &b.OwnerService)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &b, nil
}
