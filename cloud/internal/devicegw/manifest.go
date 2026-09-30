package devicegw

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/nexiq/signage/cloud/internal/httpx"
	"github.com/nexiq/signage/cloud/internal/manifest"
	"github.com/nexiq/signage/cloud/internal/store"
	"github.com/nexiq/signage/protocol/devicewire"
)

// currentManifest builds a device's manifest and records its etag, which
// bumps the version when the program changed.
func (h *Hub) currentManifest(ctx context.Context, deviceID string) (*devicewire.Manifest, bool, error) {
	m, err := manifest.Build(ctx, h.store, deviceID)
	if err != nil {
		return nil, false, err
	}
	version, changed, err := h.store.RecordManifest(ctx, deviceID, m.ETag)
	if err != nil {
		return nil, false, err
	}
	m.Version = version
	return m, changed, nil
}

// syncManifest tells a device just welcomed about its manifest, unless the
// version it reported in hello is already the current one.
func (h *Hub) syncManifest(ctx context.Context, s *session, have int64) {
	mctx, cancel := context.WithTimeout(ctx, storeTimeout)
	defer cancel()
	m, _, err := h.currentManifest(mctx, s.deviceID)
	if errors.Is(err, manifest.ErrUnclaimed) {
		return
	}
	if err != nil {
		h.log.WarnContext(ctx, "build manifest", "err", err)
		return
	}
	if m.Version != have {
		// Measured from now: the time it was offline isn't delivery time.
		if err := h.store.RestartManifestClock(mctx, s.deviceID); err != nil {
			h.log.WarnContext(ctx, "restart the manifest clock", "err", err)
		}
		_ = h.send(s, "", devicewire.TypeManifestAvailable, devicewire.ManifestAvailable{Version: m.Version, ETag: m.ETag})
	}
}

// ServeManifest answers GET /v1/device/manifest: a device, with the access
// token its socket was given, fetches what it should play. If-None-Match
// with the current etag answers 304.
func (h *Hub) ServeManifest(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		httpx.WriteProblem(w, r, http.StatusMethodNotAllowed, "method_not_allowed", "Fetch the manifest with GET.")
		return
	}
	token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	deviceID, err := h.tokens.Verify(token)
	if !ok || err != nil {
		w.Header().Set("WWW-Authenticate", `Bearer realm="nexiq-device"`)
		httpx.WriteProblem(w, r, http.StatusUnauthorized, "unauthenticated", "Send the access token from the device socket's welcome.")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), storeTimeout)
	defer cancel()
	m, _, err := h.currentManifest(ctx, deviceID)
	switch {
	case errors.Is(err, manifest.ErrUnclaimed), errors.Is(err, store.ErrNotFound):
		httpx.WriteProblem(w, r, http.StatusForbidden, "unclaimed", "This device belongs to no organization yet.")
		return
	case err != nil:
		h.log.ErrorContext(ctx, "build manifest", "device_id", deviceID, "err", err)
		httpx.WriteProblem(w, r, http.StatusInternalServerError, "internal", "Try again shortly.")
		return
	}
	w.Header().Set("ETag", m.ETag)
	w.Header().Set("Cache-Control", "no-store")
	if match := r.Header.Get("If-None-Match"); match != "" && match == m.ETag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(m)
}
