package devicegw

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/nexiq/signage/cloud/internal/httpx"
	"github.com/nexiq/signage/cloud/internal/storage"
	"github.com/nexiq/signage/cloud/internal/store"
	"github.com/nexiq/signage/cloud/internal/store/contentdb"
)

// assetTTL is how long a download link lasts: long enough to start a large
// video on a slow link (S3 honours Range, so a device resumes with a fresh
// link from here).
const assetTTL = 10 * time.Minute

var sha256Path = regexp.MustCompile(`^[0-9a-f]{64}$`)

// ServeAsset answers GET /v1/device/assets/{sha256}: a device, with its
// access token, is sent (302) to a short-lived download link for a file of
// its own organization, on the content domain. The API never streams media.
func (h *Hub) ServeAsset(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		httpx.WriteProblem(w, r, http.StatusMethodNotAllowed, "method_not_allowed", "Fetch assets with GET.")
		return
	}
	token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	deviceID, err := h.tokens.Verify(token)
	if !ok || err != nil {
		w.Header().Set("WWW-Authenticate", `Bearer realm="nexiq-device"`)
		httpx.WriteProblem(w, r, http.StatusUnauthorized, "unauthenticated", "Send the access token from the device socket's welcome.")
		return
	}
	sha := r.PathValue("sha256")
	if !sha256Path.MatchString(sha) {
		httpx.WriteProblem(w, r, http.StatusNotFound, "not_found", "No such asset.")
		return
	}
	if h.objects == nil {
		httpx.WriteProblem(w, r, http.StatusServiceUnavailable, "unavailable", "Media storage is not set up on this server.")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), storeTimeout)
	defer cancel()
	d, err := h.store.DeviceByID(ctx, "", deviceID)
	if err != nil || d.OrgID == "" || d.Status != store.DeviceActive {
		httpx.WriteProblem(w, r, http.StatusForbidden, "unclaimed", "This device belongs to no organization yet.")
		return
	}
	// Only a file its own organization stored: a checksum from another
	// tenant's manifest gets nothing.
	err = h.store.Content(ctx, d.OrgID, func(q *contentdb.Queries) error {
		_, err := q.RenditionBySHA(ctx, contentdb.RenditionBySHAParams{OrgID: d.OrgID, Sha256: sha})
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.WriteProblem(w, r, http.StatusNotFound, "not_found", "No such asset.")
		return
	}
	if err != nil {
		h.log.ErrorContext(ctx, "find asset", "device_id", deviceID, "err", err)
		httpx.WriteProblem(w, r, http.StatusInternalServerError, "internal", "Try again shortly.")
		return
	}
	url, err := h.objects.PresignGet(ctx, storage.MediaKey(d.OrgID, sha), assetTTL, "")
	if err != nil {
		h.log.ErrorContext(ctx, "sign asset", "device_id", deviceID, "err", err)
		httpx.WriteProblem(w, r, http.StatusInternalServerError, "internal", "Try again shortly.")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	http.Redirect(w, r, url, http.StatusFound) //nolint:gosec // G710: a link we signed, to a key built from a checked checksum
}
