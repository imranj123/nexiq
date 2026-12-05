package api

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/nexiq/signage/cloud/internal/blegrant"
	"github.com/nexiq/signage/cloud/internal/store"
	"github.com/nexiq/signage/protocol/devicewire"
)

// ManagementApprovalRequest carries the fresh challenge displayed by the TV.
// The organization and approving identity always come from the signed-in session.
type ManagementApprovalRequest struct {
	Nonce string `json:"nonce" minLength:"43" maxLength:"43" pattern:"^[A-Za-z0-9_-]{43}$"`
}

type managementApprovalInput struct {
	ID   string `path:"id" maxLength:"64"`
	Body ManagementApprovalRequest
}

type ManagementGrant struct {
	Grant     string    `json:"grant" doc:"Short-lived signed management proof. Keep in phone memory and present only to this device over its authenticated local session."`
	ExpiresAt time.Time `json:"expires_at"`
}

type ManagementApproval struct {
	CommandID string    `json:"command_id"`
	ExpiresAt time.Time `json:"expires_at"`
}

func (s *server) registerManagement(api huma.API) {
	huma.Register(api, operation("approve-device-management", http.MethodPost, "/v1/devices/{id}/management-approvals",
		"Approve a fresh TV management challenge", "devices", withStatus(http.StatusAccepted),
		withErrors(http.StatusNotFound, http.StatusConflict, http.StatusUnprocessableEntity, http.StatusTooManyRequests, http.StatusServiceUnavailable),
		withMaxBody(4096)), s.approveDeviceManagement)
	huma.Register(api, operation("create-device-management-grant", http.MethodPost, "/v1/devices/{id}/management-grants",
		"Authorize this phone's management session on a screen", "devices",
		withErrors(http.StatusNotFound, http.StatusConflict, http.StatusUnprocessableEntity, http.StatusTooManyRequests, http.StatusServiceUnavailable), withMaxBody(4096)), s.createDeviceManagementGrant)
}

func (s *server) approveDeviceManagement(ctx context.Context, in *managementApprovalInput) (*bodyOut[ManagementApproval], error) {
	d, grant, expires, err := s.signManagementGrant(ctx, in, true)
	if err != nil {
		return nil, err
	}
	c := caller(ctx)
	args, err := json.Marshal(map[string]string{"grant": grant})
	if err != nil {
		return nil, err
	}
	if err := s.audit(ctx, "device.management_approved", "device", d.ID, nil); err != nil {
		return nil, err
	}
	command, err := s.store.CreateLiveCommand(ctx, c.OrgID(), d.ID, devicewire.CommandManagementApprove, args, time.Until(expires), c.User().ID)
	if err != nil {
		return nil, err
	}
	if err := s.link.Deliver(ctx, d.ID, devicewire.TypeCommand, devicewire.Command{CommandID: command.ID, Name: command.Name, Args: args, ExpiresAt: expires}); err != nil {
		_ = s.store.CompleteCommand(context.WithoutCancel(ctx), d.ID, command.ID, store.CommandFailed, "Approval delivery failed. Scan a fresh code.", nil)
		return nil, huma.Error409Conflict("The screen did not receive approval. Scan a fresh code.")
	}
	return &bodyOut[ManagementApproval]{Body: ManagementApproval{CommandID: command.ID, ExpiresAt: expires}}, nil
}

func (s *server) signManagementGrant(ctx context.Context, in *managementApprovalInput, requireOnline bool) (*store.Device, string, time.Time, error) {
	c := caller(ctx)
	if c.User() == nil || c.Membership == nil || c.Support != nil {
		return nil, "", time.Time{}, huma.Error403Forbidden("Sign in as an organization owner or admin.")
	}
	nonce, err := base64.RawURLEncoding.DecodeString(in.Body.Nonce)
	if err != nil || len(nonce) != 32 || base64.RawURLEncoding.EncodeToString(nonce) != in.Body.Nonce {
		return nil, "", time.Time{}, huma.Error422UnprocessableEntity("Scan a fresh management code on the TV.")
	}
	d, err := s.visibleDevice(ctx, in.ID)
	if err != nil {
		return nil, "", time.Time{}, err
	}
	if d.Status != store.DeviceActive {
		return nil, "", time.Time{}, huma.Error409Conflict("Finish adding this screen before approving management.")
	}
	if requireOnline && s.link == nil {
		return nil, "", time.Time{}, huma.Error409Conflict("The screen is offline. Use its service PIN.")
	}
	if requireOnline {
		online, err := s.link.Online(ctx, in.ID)
		if err != nil {
			return nil, "", time.Time{}, err
		}
		if !online {
			return nil, "", time.Time{}, huma.Error409Conflict("The screen is offline. Use its service PIN.")
		}
	}
	if err := s.limit(ctx, "management-approval:"+c.User().ID, 60, time.Hour, "Too many approvals. Wait before trying again."); err != nil {
		return nil, "", time.Time{}, err
	}
	signer, err := s.grantSigner()
	if err != nil {
		return nil, "", time.Time{}, err
	}
	expires := time.Now().Add(2 * time.Minute).UTC().Truncate(time.Second)
	grant, err := signer.Sign(blegrant.Grant{Type: blegrant.Management, Device: d.ID, Nonce: in.Body.Nonce, Org: c.OrgID(), User: c.User().ID, Role: c.Role(), Expires: expires.Unix()})
	if err != nil {
		return nil, "", time.Time{}, err
	}
	return d, grant, expires, nil
}

func (s *server) createDeviceManagementGrant(ctx context.Context, in *managementApprovalInput) (*bodyOut[ManagementGrant], error) {
	d, grant, expires, err := s.signManagementGrant(ctx, in, false)
	if err != nil {
		return nil, err
	}
	if err := s.audit(ctx, "device.management_granted", "device", d.ID, nil); err != nil {
		return nil, err
	}
	return &bodyOut[ManagementGrant]{Body: ManagementGrant{Grant: grant, ExpiresAt: expires}}, nil
}
