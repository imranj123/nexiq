package api

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/nexiq/signage/cloud/internal/store"
)

// A phone sets a screen up on the screen's own network, where it has no
// internet. So before it joins, it mints a claim intent here; it hands the
// token to the screen with the Wi-Fi details, and the screen presents it as
// it comes online. The phone then polls the intent to see the screen claimed.

// claimIntentsPerHour bounds how many intents one person mints.
const claimIntentsPerHour = 30

type claimIntentCreateInput struct{ Body ClaimIntentCreate }

type claimIntentIDPath struct {
	ID string `path:"id" maxLength:"64" doc:"The claim intent's id."`
}

type claimIntentCreatedOutput struct{ Body ClaimIntentCreated }

type claimIntentOutput struct{ Body ClaimIntent }

func (s *server) registerClaimIntents(api huma.API) {
	huma.Register(api, operation("create-claim-intent", http.MethodPost, "/v1/claim-intents",
		"Mint a claim intent for a screen being set up", "devices",
		withStatus(http.StatusCreated), withErrors(http.StatusTooManyRequests)), s.createClaimIntent)
	huma.Register(api, operation("get-claim-intent", http.MethodGet, "/v1/claim-intents/{id}",
		"Where a claim intent stands", "devices", withErrors(http.StatusNotFound)), s.getClaimIntent)
}

func (s *server) createClaimIntent(ctx context.Context, in *claimIntentCreateInput) (*claimIntentCreatedOutput, error) {
	b := in.Body
	user := caller(ctx).User()
	ok, wait, err := s.store.Hit(ctx, "claim-intent:"+user.ID, claimIntentsPerHour, time.Hour)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, retryAfter(problem(http.StatusTooManyRequests, CodeRateLimited,
			"Too many screens set up in the last hour. Wait a while and try again."), wait)
	}
	if !inScope(ctx, b.WorkspaceID) {
		return nil, outOfScope()
	}
	// A screen could not redeem it: say so now, not on the TV.
	if err := s.store.DeviceRoom(ctx, orgID(ctx)); err != nil {
		if p := limitProblem(err); p != nil {
			return nil, p
		}
		return nil, err
	}
	intent, token, err := s.store.CreateClaimIntent(ctx, orgID(ctx), b.WorkspaceID, strings.TrimSpace(b.Name), user.ID)
	if errors.Is(err, store.ErrInvalidReference) {
		return nil, problem(http.StatusBadRequest, CodeInvalidReference, "That workspace does not exist in this organization.")
	}
	if err != nil {
		return nil, err
	}
	return &claimIntentCreatedOutput{Body: ClaimIntentCreated{ID: intent.ID, Intent: token, ExpiresAt: intent.ExpiresAt}}, nil
}

func (s *server) getClaimIntent(ctx context.Context, in *claimIntentIDPath) (*claimIntentOutput, error) {
	c, err := s.store.ClaimIntentByID(ctx, orgID(ctx), in.ID)
	if errors.Is(err, store.ErrNotFound) {
		return nil, notFound("The claim intent")
	}
	if err != nil {
		return nil, err
	}
	out := ClaimIntent{ID: c.ID, Status: c.Status(time.Now()), Reason: c.Rejected, Name: c.Name, ExpiresAt: c.ExpiresAt}
	if out.Status == store.IntentClaimed && c.DeviceID != "" {
		// The screen may have left the organization since; then it is not shown.
		if d, err := s.store.DeviceByID(ctx, orgID(ctx), c.DeviceID); err == nil && inScope(ctx, d.WorkspaceID) {
			dev := toDevice(d)
			out.Device = &dev
		}
	}
	return &claimIntentOutput{Body: out}, nil
}
