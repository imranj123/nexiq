package store

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/nexiq/signage/cloud/internal/billing"
)

// Platform settings: values staff change in the platform console. A key
// that was never set takes its default here.
const (
	// SettingTrialScreens is how many screens a trial may claim.
	SettingTrialScreens = "trial_screens"
	// SettingMobileCheckout is where the mobile app may start a purchase.
	SettingMobileCheckout = "mobile_checkout"
)

// MobileCheckout says on which platforms the mobile app may buy a plan.
type MobileCheckout struct {
	Android bool `json:"android"`
	IOS     bool `json:"ios"`
}

// DefaultMobileCheckout: Android buys in the app; iOS shows the plan and
// sends people to the web, until App Review has accepted it.
var DefaultMobileCheckout = MobileCheckout{Android: true}

// Setting reads a platform setting into dst; false when it was never set
// (dst is left as it was).
func (s *Store) Setting(ctx context.Context, key string, dst any) (bool, error) {
	var raw []byte
	err := s.db.QueryRow(ctx, `SELECT value FROM platform_settings WHERE key = $1`, key).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, json.Unmarshal(raw, dst)
}

// SetSetting writes a platform setting.
func (s *Store) SetSetting(ctx context.Context, key string, value any, by string) error {
	raw, err := json.Marshal(value)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(ctx,
		`INSERT INTO platform_settings (key, value, updated_by) VALUES ($1, $2, NULLIF($3, ''))
		 ON CONFLICT (key) DO UPDATE SET value = excluded.value, updated_by = excluded.updated_by, updated_at = now()`,
		key, raw, by)
	return err
}

// TrialScreens is how many screens a trial may claim.
func (s *Store) TrialScreens(ctx context.Context) (int, error) {
	n := billing.DefaultTrialScreens
	if _, err := s.Setting(ctx, SettingTrialScreens, &n); err != nil {
		return 0, err
	}
	return n, nil
}

// MobileCheckout is where the mobile app may buy a plan.
func (s *Store) MobileCheckout(ctx context.Context) (MobileCheckout, error) {
	m := DefaultMobileCheckout
	_, err := s.Setting(ctx, SettingMobileCheckout, &m)
	return m, err
}
