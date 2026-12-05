package agent

import (
	"crypto/ed25519"
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/nexiq/signage/daemon/internal/blesetup"
	"github.com/nexiq/signage/daemon/internal/management"
	"github.com/nexiq/signage/daemon/internal/playerapi"
	"github.com/nexiq/signage/daemon/internal/setup"
)

func (a *Agent) openManagement() error {
	keys, err := blesetup.LoadGrantKeys(a.o.GrantKeysPath)
	if err != nil {
		return fmt.Errorf("management approval keys: %w", err)
	}
	st := a.state.Get()
	a.management, err = management.Open(a.o.DataDir, management.Options{
		Device: a.o.Identity.ID(), Organization: st.OrgID,
		Keys: map[string]ed25519.PublicKey(keys), ClockSynced: func() bool { _, synced := a.bleClock(); return synced },
	})
	if err != nil {
		return err
	}
	a.player = playerapi.NewProtected((*playerBackend)(a))
	a.systemPlayer = playerapi.NewSystem((*playerBackend)(a))
	a.managementAPI = management.NewServer(a.management, management.ServerOptions{
		AllowedUID: a.o.ManagementUID, Binding: func() (string, string) { return a.o.Identity.ID(), a.state.Get().OrgID },
		Changed: func() { a.publishState(); kick(a.statusKick) }, Next: a.systemPlayer.Handler(),
	})
	return nil
}

func (a *Agent) managementState() *playerapi.Management {
	if a.management == nil {
		return nil
	}
	// Owner identity comes from the daemon's durable claimed state, never from
	// the phone request, QR payload or player-supplied organization name.
	if err := a.management.Bind(a.o.Identity.ID(), a.state.Get().OrgID); err != nil {
		a.log.Error("management locked after ownership persistence failure")
	}
	return &playerapi.Management{Required: true, Status: a.management.Status(), Challenge: a.management.CurrentChallenge()}
}

// A setup PIN only admits a phone to provisioning transport. A separate signed
// management challenge upgrades exactly that phone session for later changes.
func (a *Agent) mountManagementApproval() {
	if a.managementAPI == nil {
		return
	}
	a.setupAPI.Mount("POST /v1/management/challenge", func(w http.ResponseWriter, r *http.Request) {
		challenge, err := a.phoneManagementChallenge()
		if err != nil {
			http.Error(w, "Management requires a claimed screen.", http.StatusForbidden)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		_ = json.NewEncoder(w).Encode(challenge)
	})
	a.setupAPI.Mount("POST /v1/management/approve", func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			Grant string `json:"grant,omitempty"`
			PIN   string `json:"pin,omitempty"`
		}
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
		decoder.DisallowUnknownFields()
		if decoder.Decode(&request) != nil {
			http.Error(w, "Invalid approval request.", http.StatusBadRequest)
			return
		}
		var token string
		var err error
		if request.Grant != "" && request.PIN == "" {
			token, err = a.managementAPI.ApproveSession(request.Grant)
		} else if request.PIN != "" && request.Grant == "" {
			token, err = a.managementAPI.ApprovePIN(request.PIN)
		} else {
			http.Error(w, "Present one management approval or service PIN.", http.StatusBadRequest)
			return
		}
		if err != nil {
			http.Error(w, "Approval expired or did not match this screen. Scan a fresh code.", http.StatusForbidden)
			return
		}
		if !a.setupAPI.GrantManagement(r, token) {
			http.Error(w, "The setup session expired.", http.StatusUnauthorized)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusNoContent)
	})
}

func (a *Agent) phoneManagementChallenge() (*setup.ManagementInfo, error) {
	if a.management == nil {
		return &setup.ManagementInfo{Required: false}, nil
	}
	challenge, err := a.management.Challenge()
	if err != nil {
		return nil, err
	}
	return &setup.ManagementInfo{Required: true, Nonce: challenge.Nonce}, nil
}

func (a *Agent) approvePhoneManagement(grant string) (string, error) {
	if a.managementAPI == nil {
		return "", management.ErrDenied
	}
	return a.managementAPI.ApproveSession(grant)
}

func (a *Agent) requireManagement(token string) error {
	if a.management == nil {
		return nil
	}
	if err := a.management.Bind(a.o.Identity.ID(), a.state.Get().OrgID); err != nil {
		return err
	}
	return a.management.Authorize(token)
}
