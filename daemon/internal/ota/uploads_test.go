package ota

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
)

type sideload struct {
	t *testing.T
	h http.Handler
}

func newSideload(t *testing.T, r *rig) *sideload {
	mux := http.NewServeMux()
	for _, rt := range (&Uploads{M: r.m}).Routes() {
		mux.HandleFunc(rt.Pattern, rt.Handler)
	}
	return &sideload{t: t, h: mux}
}

func (s *sideload) do(method, path string, body []byte) (int, map[string]any) {
	s.t.Helper()
	req := httptest.NewRequest(method, path, bytes.NewReader(body))
	rec := httptest.NewRecorder()
	s.h.ServeHTTP(rec, req)
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

func chunkOf(body []byte, n int) []byte {
	start := n * ChunkSize
	return body[start:min(start+ChunkSize, len(body))]
}

// A phone carries a bundle to a screen, loses the setup network half way,
// asks what arrived and finishes; the screen installs it.
func TestASideloadResumesAfterTheNetworkDrops(t *testing.T) {
	r := newRig(t, nil, "boot-1")
	r.run()
	s := newSideload(t, r)
	body := bundle(2*ChunkSize + 1000)
	sum := sha256.Sum256(body)
	sha := hex.EncodeToString(sum[:])
	meta := []byte(`{"sha256":"` + sha + `","size":` + strconv.Itoa(len(body)) + `,"version":"2026.10.0"}`)

	code, up := s.do(http.MethodPost, "/v1/ota/uploads", meta)
	if code != http.StatusCreated || up["chunk_size"] != float64(ChunkSize) || up["next_chunk"] != 0.0 {
		t.Fatalf("start: %d %v", code, up)
	}
	id := up["id"].(string)
	base := "/v1/ota/uploads/" + id
	if code, _ := s.do(http.MethodPut, base+"/chunks/0", chunkOf(body, 0)); code != http.StatusOK {
		t.Fatalf("chunk 0: %d", code)
	}
	// The network drops in the middle of chunk 1: only part of it arrives.
	if code, _ := s.do(http.MethodPut, base+"/chunks/1", chunkOf(body, 1)[:1000]); code != http.StatusBadRequest {
		t.Fatalf("a short chunk: %d", code)
	}
	// Back on the network: what arrived is chunk 0 only.
	code, up = s.do(http.MethodGet, base, nil)
	if code != http.StatusOK || up["next_chunk"] != 1.0 || up["received_bytes"] != float64(ChunkSize) {
		t.Fatalf("after the drop: %d %v", code, up)
	}
	// Starting again with the same bundle carries on from there too.
	if code, up = s.do(http.MethodPost, "/v1/ota/uploads", meta); code != http.StatusOK || up["next_chunk"] != 1.0 {
		t.Fatalf("restart: %d %v", code, up)
	}
	if code, out := s.do(http.MethodPut, base+"/chunks/2", chunkOf(body, 2)); code != http.StatusConflict || out["next_chunk"] != 1.0 {
		t.Fatalf("out of order: %d %v", code, out)
	}
	if code, _ := s.do(http.MethodPost, base+"/install", nil); code != http.StatusConflict {
		t.Fatalf("install before the end: %d", code)
	}
	for _, n := range []int{1, 1, 2} { // chunk 1 twice: its answer was lost
		if code, _ := s.do(http.MethodPut, base+"/chunks/"+strconv.Itoa(n), chunkOf(body, n)); code != http.StatusOK {
			t.Fatalf("chunk %d: %d", n, code)
		}
	}
	code, st := s.do(http.MethodPost, base+"/install", nil)
	if code != http.StatusAccepted || st["sideload"] != true || st["version"] != "2026.10.0" {
		t.Fatalf("install: %d %v", code, st)
	}
	r.eventually("the install", func() bool { return len(r.power.Installs()) == 1 })
	if got := r.power.Installs()[0]; !strings.HasSuffix(got, sha+".raucb") {
		t.Fatalf("installed %s", got)
	}
	// While it installs or reboots, another can't start.
	r.eventually("the reboot", func() bool {
		r.mu.Lock()
		defer r.mu.Unlock()
		return r.rebooted == 1
	})
	if code, _ := s.do(http.MethodPost, "/v1/ota/uploads", meta); code != http.StatusConflict {
		t.Fatalf("a second sideload while rebooting: %d", code)
	}
	if code, st := s.do(http.MethodGet, "/v1/ota/status", nil); code != http.StatusOK || st["phase"] != RebootPending {
		t.Fatalf("status: %d %v", code, st)
	}
}

func TestADamagedSideloadIsRefused(t *testing.T) {
	r := newRig(t, nil, "boot-1")
	s := newSideload(t, r)
	body := bundle(1000)
	meta := []byte(`{"sha256":"` + strings.Repeat("0", 64) + `","size":1000,"version":"2026.10.0"}`)
	_, up := s.do(http.MethodPost, "/v1/ota/uploads", meta)
	base := "/v1/ota/uploads/" + up["id"].(string)
	if code, _ := s.do(http.MethodPut, base+"/chunks/0", body); code != http.StatusOK {
		t.Fatalf("chunk: %d", code)
	}
	if code, out := s.do(http.MethodPost, base+"/install", nil); code != http.StatusUnprocessableEntity || out["code"] != "checksum_mismatch" {
		t.Fatalf("damaged: %d %v", code, out)
	}
	if len(r.power.Installs()) != 0 {
		t.Fatal("installed a damaged bundle")
	}
	for _, bad := range []string{`{"sha256":"x","size":1,"version":"v"}`, `{"sha256":"` + strings.Repeat("0", 64) + `","size":0,"version":"v"}`, `{}`} {
		if code, _ := s.do(http.MethodPost, "/v1/ota/uploads", []byte(bad)); code != http.StatusBadRequest {
			t.Errorf("%s: %d", bad, code)
		}
	}
	if code, _ := s.do(http.MethodGet, "/v1/ota/uploads/../../etc", nil); code == http.StatusOK {
		t.Fatal("a path as an id")
	}
}
