package ota

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"sync"
	"time"

	"github.com/nexiq/signage/daemon/internal/fsutil"
	"github.com/nexiq/signage/protocol/devicewire"
)

// Sideloading: a phone that got a bundle from the cloud carries it to a
// screen that cannot reach the cloud, over the setup network. The phone
// sends it in chunks, in order; after the network drops it asks what
// arrived and goes on from there. Nothing installs until the whole file
// matches its checksum.
//
//	POST   /v1/ota/uploads               {sha256, size, version} → the upload
//	GET    /v1/ota/uploads/{id}          what has arrived
//	PUT    /v1/ota/uploads/{id}/chunks/{n}  chunk n (0-based), application/octet-stream
//	POST   /v1/ota/uploads/{id}/install  check and install it
//	DELETE /v1/ota/uploads/{id}          forget it
//	GET    /v1/ota/status                the update in progress
//
// The setup API serves these behind its PIN session (setup.Server.Mount).

// An upload's id is the first 16 hex digits of its checksum.
var uploadIDPattern = regexp.MustCompile(`^[0-9a-f]{16}$`)

// ChunkSize is how much one PUT carries: small enough to finish well within
// a request's deadline on a weak setup network.
const ChunkSize = 4 << 20

// MaxBundle is the largest bundle a phone may send.
const MaxBundle = 4 << 30

// chunkDeadline bounds one chunk's upload.
const chunkDeadline = 2 * time.Minute

// Upload is a sideload in progress.
type Upload struct {
	ID            string `json:"id"`
	SHA256        string `json:"sha256"`
	Size          int64  `json:"size"`
	Version       string `json:"version"`
	ChunkSize     int64  `json:"chunk_size"`
	ReceivedBytes int64  `json:"received_bytes"`
	// NextChunk is the chunk to send next.
	NextChunk int64 `json:"next_chunk"`
}

// Uploads serves the sideload routes over a Manager.
type Uploads struct {
	M  *Manager
	mu sync.Mutex
}

// Route is one sideload route: its pattern and handler.
type Route struct {
	Pattern string
	Handler http.HandlerFunc
}

// Routes lists the routes, to mount behind the setup API's session.
func (u *Uploads) Routes() []Route {
	return []Route{
		{"POST /v1/ota/uploads", u.create},
		{"GET /v1/ota/uploads/{id}", u.get},
		{"PUT /v1/ota/uploads/{id}/chunks/{n}", u.chunk},
		{"POST /v1/ota/uploads/{id}/install", u.install},
		{"DELETE /v1/ota/uploads/{id}", u.remove},
		{"GET /v1/ota/status", u.status},
	}
}

func (u *Uploads) dir() string { return u.M.o.Dir }

func (u *Uploads) paths(id string) (meta, data string) {
	base := filepath.Join(u.dir(), "upload-"+id)
	return base + ".json", base + ".part"
}

func (u *Uploads) load(id string) (*Upload, error) {
	if !uploadIDPattern.MatchString(id) {
		return nil, os.ErrNotExist
	}
	meta, data := u.paths(id)
	b, err := os.ReadFile(meta) //nolint:gosec // G304: a checked id in the daemon's own directory
	if err != nil {
		return nil, err
	}
	var up Upload
	if err := json.Unmarshal(b, &up); err != nil {
		return nil, err
	}
	st, err := os.Stat(data)
	switch {
	case errors.Is(err, os.ErrNotExist):
		up.ReceivedBytes = 0
	case err != nil:
		return nil, err
	default:
		up.ReceivedBytes = st.Size()
	}
	up.NextChunk = up.ReceivedBytes / up.ChunkSize
	return &up, nil
}

func (u *Uploads) create(w http.ResponseWriter, r *http.Request) {
	var body struct {
		SHA256  string `json:"sha256"`
		Size    int64  `json:"size"`
		Version string `json:"version"`
	}
	if err := decode(w, r, &body); err != nil {
		return
	}
	switch {
	case !shaPattern.MatchString(body.SHA256):
		problem(w, http.StatusBadRequest, "bad_request", "sha256 is the bundle's checksum: 64 hex digits.")
		return
	case body.Size <= 0 || body.Size > MaxBundle:
		problem(w, http.StatusBadRequest, "bad_request", "size is the bundle's size, up to 4 GiB.")
		return
	case body.Version == "" || len(body.Version) > 64:
		problem(w, http.StatusBadRequest, "bad_request", "version is the bundle's version.")
		return
	case !u.M.Supported():
		problem(w, http.StatusConflict, "unsupported", "This screen's software can't install updates.")
		return
	case u.M.Busy():
		problem(w, http.StatusConflict, "busy", "An update is already installing on this screen.")
		return
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	id := body.SHA256[:16]
	if up, err := u.load(id); err == nil && up.SHA256 == body.SHA256 && up.Size == body.Size {
		writeJSON(w, http.StatusOK, up) // the same bundle again: carry on
		return
	}
	// One sideload at a time: drop any other.
	u.dropAll()
	if free := freeBytes(filepath.Join(u.dir(), "x")); free >= 0 && free < body.Size+spare {
		problem(w, http.StatusInsufficientStorage, "no_space", "There isn't room for the update on this screen.")
		return
	}
	up := Upload{ID: id, SHA256: body.SHA256, Size: body.Size, Version: body.Version, ChunkSize: ChunkSize}
	meta, _ := u.paths(id)
	raw, _ := json.Marshal(up)
	if err := fsutil.WriteFileAtomic(meta, raw, 0o600); err != nil {
		problem(w, http.StatusInternalServerError, "storage", "Could not start the upload.")
		return
	}
	writeJSON(w, http.StatusCreated, up)
}

// dropAll removes every sideload in progress (u.mu held).
func (u *Uploads) dropAll() {
	matches, _ := filepath.Glob(filepath.Join(u.dir(), "upload-*"))
	for _, p := range matches {
		_ = os.Remove(p)
	}
}

func (u *Uploads) get(w http.ResponseWriter, r *http.Request) {
	u.mu.Lock()
	up, err := u.load(r.PathValue("id"))
	u.mu.Unlock()
	if err != nil {
		problem(w, http.StatusNotFound, "not_found", "No such upload; start it again.")
		return
	}
	writeJSON(w, http.StatusOK, up)
}

// chunk appends chunk n. Chunks come in order; one already received is
// accepted again (the answer to it was lost), one beyond the next is
// refused with what to send instead.
func (u *Uploads) chunk(w http.ResponseWriter, r *http.Request) {
	_ = http.NewResponseController(w).SetReadDeadline(time.Now().Add(chunkDeadline))
	n, err := strconv.ParseInt(r.PathValue("n"), 10, 64)
	if err != nil || n < 0 {
		problem(w, http.StatusBadRequest, "bad_request", "The chunk number is 0 or more.")
		return
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	up, err := u.load(r.PathValue("id"))
	if err != nil {
		problem(w, http.StatusNotFound, "not_found", "No such upload; start it again.")
		return
	}
	start := n * up.ChunkSize
	switch {
	case start >= up.Size:
		problem(w, http.StatusBadRequest, "bad_request", "The bundle has no chunk "+strconv.FormatInt(n, 10)+".")
		return
	case start+up.ChunkSize <= up.ReceivedBytes || (start < up.ReceivedBytes && up.ReceivedBytes == up.Size):
		writeJSON(w, http.StatusOK, up) // already here
		return
	case start != up.ReceivedBytes:
		writeJSONStatus(w, http.StatusConflict, map[string]any{
			"status": http.StatusConflict, "code": "out_of_order",
			"detail": "Send chunk " + strconv.FormatInt(up.NextChunk, 10) + " next.", "next_chunk": up.NextChunk,
		})
		return
	}
	want := min(up.ChunkSize, up.Size-start)
	_, data := u.paths(up.ID)
	f, err := os.OpenFile(data, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600) //nolint:gosec // G304: a checked id
	if err != nil {
		problem(w, http.StatusInternalServerError, "storage", "Could not store the chunk.")
		return
	}
	written, copyErr := io.Copy(f, io.LimitReader(r.Body, want+1))
	syncErr := f.Sync()
	closeErr := f.Close()
	if copyErr != nil || written != want || syncErr != nil || closeErr != nil {
		// Keep only whole chunks, so the next attempt starts clean.
		_ = os.Truncate(data, start)
		if copyErr == nil && written != want {
			problem(w, http.StatusBadRequest, "bad_chunk", "Chunk "+strconv.FormatInt(n, 10)+" must be "+
				strconv.FormatInt(want, 10)+" bytes.")
			return
		}
		problem(w, http.StatusBadRequest, "interrupted", "The chunk did not arrive whole; send it again.")
		return
	}
	up.ReceivedBytes = start + written
	up.NextChunk = up.ReceivedBytes / up.ChunkSize
	writeJSON(w, http.StatusOK, up)
}

func (u *Uploads) install(w http.ResponseWriter, r *http.Request) {
	u.mu.Lock()
	defer u.mu.Unlock()
	up, err := u.load(r.PathValue("id"))
	if err != nil {
		problem(w, http.StatusNotFound, "not_found", "No such upload; start it again.")
		return
	}
	if up.ReceivedBytes != up.Size {
		problem(w, http.StatusConflict, "incomplete", "Send the rest of the bundle first.")
		return
	}
	_, data := u.paths(up.ID)
	want := devicewire.Bundle{SHA256: up.SHA256, Size: up.Size}
	if ok, err := checksum(data, want); err != nil || !ok {
		u.dropAll()
		problem(w, http.StatusUnprocessableEntity, "checksum_mismatch", "The bundle arrived damaged; send it again.")
		return
	}
	bundle := filepath.Join(u.dir(), up.SHA256+".raucb")
	if err := os.Rename(data, bundle); err != nil {
		problem(w, http.StatusInternalServerError, "storage", "Could not keep the bundle.")
		return
	}
	u.dropAll()
	switch err := u.M.Sideload(bundle, up.SHA256, up.Size, up.Version); {
	case errors.Is(err, ErrBusy):
		problem(w, http.StatusConflict, "busy", "An update is already installing on this screen.")
		return
	case err != nil:
		problem(w, http.StatusConflict, "unsupported", "This screen's software can't install updates.")
		return
	}
	writeJSON(w, http.StatusAccepted, u.M.Status())
}

func (u *Uploads) remove(w http.ResponseWriter, r *http.Request) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if _, err := u.load(r.PathValue("id")); err == nil {
		u.dropAll()
	}
	w.WriteHeader(http.StatusNoContent)
}

func (u *Uploads) status(w http.ResponseWriter, _ *http.Request) {
	s := u.M.Status()
	if s == nil {
		writeJSON(w, http.StatusOK, map[string]any{"phase": "idle"})
		return
	}
	writeJSON(w, http.StatusOK, s)
}

func decode(w http.ResponseWriter, r *http.Request, dst any) error {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		problem(w, http.StatusBadRequest, "bad_request", "The body is not the JSON this route takes.")
		return err
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeJSONStatus(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func problem(w http.ResponseWriter, status int, code, detail string) {
	writeJSONStatus(w, status, map[string]any{"status": status, "code": code, "detail": detail})
}
