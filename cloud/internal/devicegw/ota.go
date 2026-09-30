package devicegw

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/nexiq/signage/cloud/internal/httpx"
	"github.com/nexiq/signage/cloud/internal/store"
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
	url, err := h.objects.PresignGet(ctx, rel.BundleKey, bundleTTL, "")
	if err != nil {
		h.log.ErrorContext(ctx, "sign bundle", "device_id", deviceID, "err", err)
		httpx.WriteProblem(w, r, http.StatusInternalServerError, "internal", "Try again shortly.")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	http.Redirect(w, r, url, http.StatusFound) //nolint:gosec // G710: a link we signed, to the release's own key
}
