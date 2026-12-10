package devicegw

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/nexiq/signage/cloud/internal/httpx"
	"github.com/nexiq/signage/cloud/internal/store"
	"github.com/nexiq/signage/protocol/devicewire"
)

// bundleTTL is how long a bundle link lasts: long enough for a slow
// download to start; a resumed one asks again.
const bundleTTL = time.Hour

// ServeBundle answers GET /v1/device/ota/{offer}/bundle: a 302 to the
// offered bundle in storage, for the device the offer was made to, while
// the offer is open.
func (h *Hub) ServeBundle(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		httpx.WriteProblem(w, r, http.StatusMethodNotAllowed, "method_not_allowed", "Fetch the bundle with GET.")
		return
	}
	token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	deviceID, err := h.tokens.Verify(token)
	if !ok || err != nil {
		w.Header().Set("WWW-Authenticate", `Bearer realm="nexiq-device"`)
		httpx.WriteProblem(w, r, http.StatusUnauthorized, "unauthenticated", "Send the access token from the device socket's welcome.")
		return
	}
	if h.objects == nil {
		httpx.WriteProblem(w, r, http.StatusServiceUnavailable, "unavailable", "Storage is not set up on this server.")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), storeTimeout)
	defer cancel()
	a, err := h.store.AttemptByOffer(ctx, r.PathValue("offer"))
	switch {
	case errors.Is(err, store.ErrNotFound) || (err == nil && a.DeviceID != deviceID):
		httpx.WriteProblem(w, r, http.StatusNotFound, "not_found", "No such offer for this device.")
		return
	case err != nil:
		h.log.ErrorContext(ctx, "find ota offer", "device_id", deviceID, "err", err)
		httpx.WriteProblem(w, r, http.StatusInternalServerError, "internal", "Try again shortly.")
		return
	case a.Finished():
		httpx.WriteProblem(w, r, http.StatusGone, "offer_closed", "The offer was withdrawn or is over.")
		return
	}
	rel, err := h.store.ReleaseByID(ctx, a.ReleaseID)
	if err != nil || rel.Status != store.ReleaseReady {
		httpx.WriteProblem(w, r, http.StatusGone, "offer_closed", "The release is no longer offered.")
		return
	}
	trust, err := h.store.DeviceTrustByID(ctx, deviceID)
	if err != nil || trust.Status == store.DeviceRetired {
		httpx.WriteProblem(w, r, http.StatusForbidden, "revoked", "This device is no longer authorized.")
		return
	}
	if a.Rescue {
		eligible, err := h.store.RescueEligible(ctx, rel.ID)
		if err != nil || !eligible {
			httpx.WriteProblem(w, r, http.StatusGone, "offer_closed", "Rescue approval was withdrawn.")
			return
		}
	}
	url, err := h.objects.PresignGet(ctx, rel.BundleKey, bundleTTL, "")
	if err != nil {
		h.log.ErrorContext(ctx, "sign bundle", "device_id", deviceID, "err", err)
		httpx.WriteProblem(w, r, http.StatusInternalServerError, "internal", "Try again shortly.")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	http.Redirect(w, r, url, http.StatusFound) //nolint:gosec // G710: a link we signed, to the release's own key
}

// ServeRecoveryOffer discovers firmware only for the currently authenticated
// recovery unit, never organization data or configuration.
func (h *Hub) ServeRecoveryOffer(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	deviceID, err := h.tokens.Verify(token)
	if !ok || err != nil {
		httpx.WriteProblem(w, r, http.StatusUnauthorized, "unauthenticated", "A current device token is required.")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), storeTimeout)
	defer cancel()
	attempt, rel, err := h.store.RescueOffer(ctx, deviceID)
	if errors.Is(err, store.ErrNotFound) {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if err != nil {
		httpx.WriteProblem(w, r, http.StatusServiceUnavailable, "unavailable", "Try again shortly.")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(devicewire.OtaOffer{
		Recovery: true, OfferID: attempt.OfferID, Version: rel.Version,
		Channel: rel.Channel, Compatible: rel.Compatible, Mandatory: true, Bundle: devicewire.Bundle{SHA256: rel.SHA256, Size: rel.Size},
	})
}

// ServePublicRescue exposes only approved firmware metadata. A legacy unit
// that lost its software key cannot authenticate or recover organization data.
func (h *Hub) ServePublicRescue(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	compatible, channel := r.PathValue("compatible"), r.PathValue("channel")
	if len(compatible) == 0 || len(compatible) > 64 || (channel != "stable" && channel != "beta" && channel != "dev") {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), storeTimeout)
	defer cancel()
	rel, err := h.store.RescueRelease(ctx, compatible, channel)
	if errors.Is(err, store.ErrNotFound) {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if err != nil {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	// Intentionally omit notes, users, organizations, attempts and device IDs.
	_ = json.NewEncoder(w).Encode(devicewire.OtaOffer{
		Recovery: true, OfferID: rel.ID, Version: rel.Version,
		Channel: rel.Channel, Compatible: rel.Compatible, Mandatory: true, Bundle: devicewire.Bundle{SHA256: rel.SHA256, Size: rel.Size},
	})
}

// ServePublicRescueBundle rechecks approval on every resumed download.
func (h *Hub) ServePublicRescueBundle(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), storeTimeout)
	defer cancel()
	id := r.PathValue("release")
	eligible, err := h.store.RescueEligible(ctx, id)
	if err != nil {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	if !eligible {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	rel, err := h.store.ReleaseByID(ctx, id)
	if err != nil || h.objects == nil {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	url, err := h.objects.PresignGet(ctx, rel.BundleKey, bundleTTL, "")
	if err != nil {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	http.Redirect(w, r, url, http.StatusFound) //nolint:gosec // G710: firmware storage URL from configured signer
}
