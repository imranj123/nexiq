package api_test

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/nexiq/signage/cloud/internal/api"
	"github.com/nexiq/signage/cloud/internal/httpx"
	"github.com/nexiq/signage/cloud/internal/storage"
	"github.com/nexiq/signage/cloud/internal/storage/storagetest"
	"github.com/nexiq/signage/cloud/internal/store"
)

// recMedia records what the API asked the media worker to do.
type recMedia struct {
	mu        sync.Mutex
	processed []string
	imported  []string
}

func (m *recMedia) ProcessMedia(_ context.Context, _ *store.Store, org, id, _ string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.processed = append(m.processed, org+"/"+id)
	return nil
}

func (m *recMedia) ImportMedia(_ context.Context, _ *store.Store, org, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.imported = append(m.imported, org+"/"+id)
	return nil
}

type mediaFixture struct {
	*apiFixture
	objects *storage.Store
	jobs    *recMedia
}

func newMediaFixture(t *testing.T) *mediaFixture {
	t.Helper()
	f := &mediaFixture{apiFixture: newAPIFixture(t, nil), objects: storagetest.New(t), jobs: &recMedia{}}
	f.h = httpx.Chain(api.New(api.Deps{Store: f.store, Box: testBox(), Mail: &recMail{}, Objects: f.objects, Media: f.jobs}), httpx.RequestIDs())
	return f
}

// putPart sends one part's bytes to its signed URL, as a browser would.
func putPart(t *testing.T, url string, body []byte) string {
	t.Helper()
	req, _ := http.NewRequestWithContext(context.Background(), http.MethodPut, url, bytes.NewReader(body))
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(res.Body)
		t.Fatalf("PUT part: %d %s", res.StatusCode, b)
	}
	return res.Header.Get("ETag")
}

type startedUpload struct {
	id, media string
	parts     []map[string]any
	partSize  int64
}

func (f *mediaFixture) start(t *testing.T, size int64, contentType string) startedUpload {
	t.Helper()
	res := f.acme(t, http.MethodPost, "/v1/media/uploads",
		fmt.Sprintf(`{"name":"Promo","size":%d,"content_type":%q}`, size, contentType))
	if res.code != http.StatusCreated {
		t.Fatalf("start upload: %d %s", res.code, res.raw)
	}
	up := startedUpload{id: res.body["id"].(string), partSize: int64(res.body["part_size"].(float64))}
	up.media = res.body["media"].(map[string]any)["id"].(string)
	for _, p := range res.body["parts"].([]any) {
		up.parts = append(up.parts, p.(map[string]any))
	}
	return up
}

// A file goes to storage in parts on signed URLs, is checked when the client
// says it is done, and is handed to the media worker.
func TestAFileIsUploadedInPartsAndHandedToTheWorker(t *testing.T) {
	f := newMediaFixture(t)
	size := int64(8<<20 + 10) // two parts: 8 MiB and 10 bytes
	up := f.start(t, size, "video/mp4")
	if up.partSize != 8<<20 || len(up.parts) != 2 || up.parts[1]["size"] != float64(10) {
		t.Fatalf("upload: part size %d, parts %v", up.partSize, up.parts)
	}
	got := f.acme(t, http.MethodGet, "/v1/media/"+up.media, "")
	if got.body["status"] != "uploading" || got.body["kind"] != "video" || got.body["content_type"] != "video/mp4" {
		t.Fatalf("media while uploading: %s", got.raw)
	}

	first := bytes.Repeat([]byte{1}, 8<<20)
	e1 := putPart(t, up.parts[0]["url"].(string), first)
	// Completing with a part missing says what is missing.
	res := f.acme(t, http.MethodPost, "/v1/media/uploads/"+up.id+"/complete",
		fmt.Sprintf(`{"parts":[{"number":1,"etag":%q},{"number":2,"etag":"x"}]}`, e1))
	if res.code != http.StatusBadRequest || res.problem(t) != "upload_incomplete" || !strings.Contains(res.raw, "1 of 2 parts") {
		t.Fatalf("complete with a part missing: %d %s", res.code, res.raw)
	}
	e2 := putPart(t, up.parts[1]["url"].(string), []byte("0123456789"))
	// A part the client did not send (its ETag differs) is refused.
	res = f.acme(t, http.MethodPost, "/v1/media/uploads/"+up.id+"/complete",
		fmt.Sprintf(`{"parts":[{"number":1,"etag":%q},{"number":2,"etag":"\"deadbeef\""}]}`, e1))
	if res.code != http.StatusBadRequest || !strings.Contains(res.raw, "Part 2") {
		t.Fatalf("complete with a foreign ETag: %d %s", res.code, res.raw)
	}
	res = f.acme(t, http.MethodPost, "/v1/media/uploads/"+up.id+"/complete",
		fmt.Sprintf(`{"parts":[{"number":1,"etag":%q},{"number":2,"etag":%q}]}`, e1, e2))
	if res.code != http.StatusOK || res.body["status"] != "processing" {
		t.Fatalf("complete: %d %s", res.code, res.raw)
	}
	o, err := f.objects.Head(context.Background(), storage.UploadKey(f.acmeID, up.id))
	if err != nil || o.Size != size {
		t.Fatalf("the joined file: %+v %v", o, err)
	}
	if len(f.jobs.processed) != 1 || f.jobs.processed[0] != f.acmeID+"/"+up.media {
		t.Fatalf("worker asked for %v", f.jobs.processed)
	}
	// Done: the upload is gone.
	if res := f.acme(t, http.MethodPost, "/v1/media/uploads/"+up.id+"/parts", `{"from":1,"to":1}`); res.code != http.StatusNotFound {
		t.Fatalf("parts after completion: %d %s", res.code, res.raw)
	}
}

func TestMorePartURLsAreSignedInBatches(t *testing.T) {
	f := newMediaFixture(t)
	up := f.start(t, 1<<30, "video/mp4") // 128 parts of 8 MiB
	if len(up.parts) != 100 {
		t.Fatalf("first batch: %d parts", len(up.parts))
	}
	res := f.acme(t, http.MethodPost, "/v1/media/uploads/"+up.id+"/parts", `{"from":101,"to":128}`)
	parts, _ := res.body["parts"].([]any)
	if res.code != http.StatusOK || len(parts) != 28 || parts[27].(map[string]any)["number"] != float64(128) {
		t.Fatalf("more parts: %d %s", res.code, res.raw)
	}
	for _, body := range []string{`{"from":120,"to":129}`, `{"from":5,"to":4}`, `{"from":1,"to":101}`} {
		if res := f.acme(t, http.MethodPost, "/v1/media/uploads/"+up.id+"/parts", body); res.code != http.StatusBadRequest {
			t.Fatalf("parts %s: %d %s", body, res.code, res.raw)
		}
	}
	// Another organization cannot see it.
	globex := mobileSession(t, f.store, "owner@globex.test", "globex")
	if res := do(t, f.h, http.MethodPost, "/v1/media/uploads/"+up.id+"/parts", globex, "globex", `{"from":1,"to":1}`); res.code != http.StatusNotFound {
		t.Fatalf("another org's upload: %d %s", res.code, res.raw)
	}
}

func TestAnUploadCanBeCancelled(t *testing.T) {
	f := newMediaFixture(t)
	up := f.start(t, 1000, "image/png")
	if res := f.acme(t, http.MethodDelete, "/v1/media/uploads/"+up.id, ""); res.code != http.StatusNoContent {
		t.Fatalf("cancel: %d %s", res.code, res.raw)
	}
	if res := f.acme(t, http.MethodGet, "/v1/media/"+up.media, ""); res.code != http.StatusNotFound {
		t.Fatalf("the media item stayed: %d %s", res.code, res.raw)
	}
}

func TestUploadsStayWithinTheStorageAllowance(t *testing.T) {
	f := newMediaFixture(t)
	if _, err := f.platform.Exec(context.Background(), `UPDATE organizations SET storage_quota_bytes = 5000 WHERE id = $1`, f.acmeID); err != nil {
		t.Fatal(err)
	}
	f.start(t, 3000, "image/png")
	// The first upload counts while it is in progress.
	res := f.acme(t, http.MethodPost, "/v1/media/uploads", `{"name":"Big","size":3000,"content_type":"image/png"}`)
	if res.code != http.StatusRequestEntityTooLarge || res.problem(t) != "quota_exceeded" {
		t.Fatalf("over the allowance: %d %s", res.code, res.raw)
	}
}

func TestUploadRequestsAreChecked(t *testing.T) {
	f := newMediaFixture(t)
	for _, body := range []string{
		`{"name":"x","size":1,"content_type":"application/pdf"}`,
		`{"name":"x","size":0,"content_type":"image/png"}`,
		`{"name":"x","size":4294967297,"content_type":"video/mp4"}`,
	} {
		if res := f.acme(t, http.MethodPost, "/v1/media/uploads", body); res.code != http.StatusUnprocessableEntity && res.code != http.StatusBadRequest {
			t.Fatalf("%s: %d %s", body, res.code, res.raw)
		}
	}
	// Without storage the server says so.
	plain := newAPIFixture(t, nil)
	if res := plain.acme(t, http.MethodPost, "/v1/media/uploads", `{"name":"x","size":1,"content_type":"image/png"}`); res.code != http.StatusServiceUnavailable {
		t.Fatalf("no storage: %d %s", res.code, res.raw)
	}
}

// Media added by URL is imported by the worker, never fetched by screens.
func TestMediaAddedByURLIsImported(t *testing.T) {
	f := newMediaFixture(t)
	res := f.acme(t, http.MethodPost, "/v1/media", `{"name":"Burger","url":"https://cdn.test/burger.png"}`)
	if res.code != http.StatusCreated || res.body["status"] != "importing" || res.body["url"] != "https://cdn.test/burger.png" {
		t.Fatalf("add by URL: %d %s", res.code, res.raw)
	}
	if len(f.jobs.imported) != 1 || f.jobs.imported[0] != f.acmeID+"/"+res.body["id"].(string) {
		t.Fatalf("imports asked: %v", f.jobs.imported)
	}
	for _, u := range []string{"ftp://cdn.test/x.png", "file:///etc/passwd", "javascript:alert(1)"} {
		if res := f.acme(t, http.MethodPost, "/v1/media", `{"name":"x","url":"`+u+`"}`); res.code != http.StatusBadRequest {
			t.Fatalf("%s: %d %s", u, res.code, res.raw)
		}
	}
}

// Stored files are shown through short-lived links on the storage's public
// endpoint, never by the API.
func TestStoredMediaIsViewedThroughSignedLinks(t *testing.T) {
	f := newMediaFixture(t)
	ctx := context.Background()
	id := f.made(t, "/v1/media", `{"name":"Burger","url":"https://cdn.test/burger.png"}`)
	sha := strings.Repeat("ab", 32)
	if _, err := f.platform.Exec(ctx, `UPDATE media_assets SET status = 'ready', sha256 = $3, thumb_sha256 = $3 WHERE org_id = $1 AND id = $2`, f.acmeID, id, sha); err != nil {
		t.Fatal(err)
	}
	if _, err := f.platform.Exec(ctx, `INSERT INTO media_renditions (org_id, media_id, profile, sha256, size, content_type, width, height)
		VALUES ($1, $2, 'original', $3, 1234, 'image/png', 640, 480), ($1, $2, 'image', $3, 1234, 'image/png', 640, 480)`, f.acmeID, id, sha); err != nil {
		t.Fatal(err)
	}
	res := f.acme(t, http.MethodGet, "/v1/media/"+id, "")
	url, _ := res.body["url"].(string)
	thumb, _ := res.body["thumbnail_url"].(string)
	if !strings.Contains(url, "/media/"+f.acmeID+"/"+sha+"?") || !strings.Contains(url, "X-Amz-Signature=") ||
		!strings.Contains(thumb, "/thumbs/"+f.acmeID+"/"+sha+".jpg?") {
		t.Fatalf("links: url %q thumb %q", url, thumb)
	}
	if r := res.body["renditions"].([]any); len(r) != 2 || r[0].(map[string]any)["profile"] != "image" {
		t.Fatalf("renditions: %s", res.raw)
	}
	list := f.acme(t, http.MethodGet, "/v1/media", "")
	items := list.body["items"].([]any)
	if len(items) != 1 || !strings.Contains(items[0].(map[string]any)["url"].(string), "X-Amz-Signature=") {
		t.Fatalf("list: %s", list.raw)
	}
}
