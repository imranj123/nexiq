package agent

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/nexiq/signage/daemon/internal/playerapi"
	"github.com/nexiq/signage/daemon/internal/state"
	"github.com/nexiq/signage/protocol/devicewire"
)

type homeWrite struct {
	id     string
	result chan devicewire.HomePreferencesResult
}

func (b *playerBackend) SaveHome(ctx context.Context, edit playerapi.HomeEdit) error {
	a := (*Agent)(b)
	st := a.state.Get()
	if !st.Claimed || st.OrgID == "" || st.ManagedHome == "" || st.HomeVersion != edit.Version {
		return playerapi.ErrHomeConflict
	}
	env, err := devicewire.NewEnvelope("", devicewire.TypeHomePreferencesSet, devicewire.HomePreferencesSet{
		OrganizationID: st.OrgID, Version: edit.Version, Preferences: edit.Preferences,
	})
	if err != nil {
		return err
	}
	write := &homeWrite{id: env.ID, result: make(chan devicewire.HomePreferencesResult, 1)}
	a.mu.Lock()
	if a.homeWrite != nil {
		a.mu.Unlock()
		return playerapi.ErrHomeConflict
	}
	a.homeWrite = write
	a.mu.Unlock()
	defer func() {
		a.mu.Lock()
		a.homeWrite = nil
		a.mu.Unlock()
	}()
	if err := a.link.SendEnvelope(env); err != nil {
		return err
	}
	// A lost reply may follow a successful write. Reconcile from the
	// manifest without retrying the write against a different revision.
	defer a.requestSync(0, true)
	wait, cancel := context.WithTimeout(ctx, 7*time.Second)
	defer cancel()
	select {
	case <-wait.Done():
		return wait.Err()
	case result := <-write.result:
		if result.Status == devicewire.HomeConflict {
			return playerapi.ErrHomeConflict
		}
		if result.Status != devicewire.HomeSaved || result.Version != edit.Version+1 {
			return errors.New("cloud did not confirm Home preferences")
		}
		raw, err := json.Marshal(edit.Preferences)
		if err != nil {
			return err
		}
		applied := false
		changed, err := a.state.Update(func(s *state.State) {
			if s.Claimed && s.OrgID == st.OrgID && s.ManagedHome != "" &&
				s.HomeVersion >= edit.Version && s.HomeVersion <= result.Version {
				s.ManagedHome, s.HomeVersion = string(raw), result.Version
				applied = true
			}
		})
		if changed {
			a.publishState()
		}
		if err == nil && !applied {
			return playerapi.ErrHomeConflict
		}
		return err
	}
}

func (a *Agent) homeReply(env devicewire.Envelope) {
	var result devicewire.HomePreferencesResult
	if env.Type == devicewire.TypeHomePreferencesResult && env.Into(&result) != nil {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.homeWrite == nil || a.homeWrite.id != env.Re {
		return
	}
	select {
	case a.homeWrite.result <- result:
	default:
	}
}
