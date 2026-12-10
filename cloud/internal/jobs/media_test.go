package jobs_test

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/nexiq/signage/cloud/internal/jobs"
	"github.com/nexiq/signage/cloud/internal/media"
	"github.com/nexiq/signage/cloud/internal/storage"
	"github.com/nexiq/signage/cloud/internal/storage/storagetest"
	"github.com/nexiq/signage/cloud/internal/store"
	"github.com/nexiq/signage/cloud/internal/testdb"
)

type mediaRig struct {
	t     *testing.T
	pool  *pgxpool.Pool
	m     *jobs.Media
	mu    sync.Mutex
	ready []string
}

func newMediaRig(t *testing.T) *mediaRig {
	t.Helper()
	tool, err := media.New(t.TempDir())
	if err != nil {
		t.Skip("needs ffmpeg and ffprobe:", err)
	}
	pool, tenant := testdb.NewPools(t)
	r := &mediaRig{t: t, pool: pool}
	r.m = &jobs.Media{
		Store: store.New(pool, tenant), Objects: storagetest.New(t), Tool: tool,
		Fetch: media.NewFetcher(jobs.MaxMediaBytes, true), Log: slog.New(slog.DiscardHandler),
	}
	r.m.Ready = func(_ context.Context, org string) {
		r.mu.Lock()
		defer r.mu.Unlock()
		r.ready = append(r.ready, org)
	}
	r.exec(`INSERT INTO organizations (id, name, slug) VALUES ('org_1', 'Acme', 'acme')`)
	return r
}

func (r *mediaRig) exec(q string, args ...any) {
	r.t.Helper()
	if _, err := r.pool.Exec(context.Background(), q, args...); err != nil {
		r.t.Fatalf("%s: %v", q, err)
	}
}

func (r *mediaRig) media(id string) (status, errCode, kind string, sha *string) {
	r.t.Helper()
	var e *string
	if err := r.pool.QueryRow(context.Background(), `SELECT status, error, kind, sha256 FROM media_assets WHERE id = $1`, id).
		Scan(&status, &e, &kind, &sha); err != nil {
		r.t.Fatal(err)
	}
	if e != nil {
		errCode = *e
	}
	return status, errCode, kind, sha
}

func (r *mediaRig) renditions(id string) map[string]string {
	r.t.Helper()
	rows, err := r.pool.Query(context.Background(), `SELECT profile, sha256 FROM media_renditions WHERE media_id = $1`, id)
	if err != nil {
		r.t.Fatal(err)
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var p, s string
		if err := rows.Scan(&p, &s); err != nil {
			r.t.Fatal(err)
		}
		out[p] = s
	}
	return out
}

// upload puts a file where a completed upload leaves it.
func (r *mediaRig) upload(key, path string) {
	r.t.Helper()
	f, err := os.Open(path) //nolint:gosec // G304: test fixture
	if err != nil {
		r.t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	st, _ := f.Stat()
	if err := r.m.Objects.Put(context.Background(), key, f, st.Size(), ""); err != nil {
		r.t.Fatal(err)
	}
}

func (r *mediaRig) process(id, key string, attempt int) error {
	w := &jobs.ProcessMedia{Media: r.m}
	return w.Work(context.Background(), &river.Job[jobs.ProcessMediaArgs]{
		JobRow: &rivertype.JobRow{ID: 1, Attempt: attempt, MaxAttempts: 5},
		Args:   jobs.ProcessMediaArgs{OrgID: "org_1", MediaID: id, SourceKey: key},
	})
}

func ffmpegFixture(t *testing.T, args ...string) string {
	t.Helper()
	out := filepath.Join(t.TempDir(), "fixture.mp4")
	cmd := exec.Command("ffmpeg", append(append([]string{"-nostdin", "-hide_banner", "-loglevel", "error", "-y"}, args...), out)...) //nolint:gosec // G204: test
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("fixture: %v %s", err, b)
	}
	return out
}

// An uploaded video is stored by checksum with both renditions and a
// thumbnail, the item turns ready, the uploaded copy goes, and the screens
// are told.
func TestAnUploadedVideoIsProcessed(t *testing.T) {
	r := newMediaRig(t)
	ctx := context.Background()
	src := ffmpegFixture(t, "-f", "lavfi", "-i", "testsrc=size=320x240:rate=10:duration=1", "-c:v", "libx264", "-preset", "ultrafast")
	key := storage.UploadKey("org_1", "upl_1")
	r.upload(key, src)
	r.exec(`INSERT INTO media_assets (org_id, id, name, kind, status, size) VALUES ('org_1', 'med_1', 'Clip', 'video', 'processing', 1)`)

	if err := r.process("med_1", key, 1); err != nil {
		t.Fatal(err)
	}
	status, _, kind, sha := r.media("med_1")
	rends := r.renditions("med_1")
	if status != "ready" || kind != "video" || sha == nil || rends["original"] != *sha {
		t.Fatalf("after processing: %s %s %v %v", status, kind, sha, rends)
	}
	for _, p := range []string{"original", media.ProfileH264, media.ProfileH264720, media.ProfileHEVC} {
		if rends[p] == "" {
			t.Fatalf("missing %s rendition", p)
		}
		if _, err := r.m.Objects.Head(ctx, storage.MediaKey("org_1", rends[p])); err != nil {
			t.Fatalf("%s not stored: %v", p, err)
		}
	}
	// Simulate a video published before the 720p profile was introduced.
	r.exec(`DELETE FROM media_renditions WHERE org_id = 'org_1' AND media_id = 'med_1' AND profile = 'h264-720'`)
	optimizer := &jobs.OptimizeVideo720{Media: r.m}
	job := &river.Job[jobs.OptimizeVideo720Args]{Args: jobs.OptimizeVideo720Args{OrgID: "org_1", MediaID: "med_1"}}
	for range 2 {
		if err := optimizer.Work(ctx, job); err != nil {
			t.Fatal(err)
		}
	}
	updated := r.renditions("med_1")
	if len(updated) != len(rends) || updated["h264-720"] == "" {
		t.Fatalf("optimized video is missing a rendition: %v", updated)
	}
	for _, p := range []string{"original", media.ProfileH264, media.ProfileHEVC} {
		if updated[p] != rends[p] {
			t.Fatalf("optimizing the video replaced %s", p)
		}
	}
	if status, _, _, _ := r.media("med_1"); status != "ready" {
		t.Fatalf("optimizing a published video changed its status to %s", status)
	}
	var thumb string
	var w, h int32
	var dur int64
	if err := r.pool.QueryRow(ctx, `SELECT thumb_sha256, width, height, duration_ms FROM media_assets WHERE id = 'med_1'`).Scan(&thumb, &w, &h, &dur); err != nil {
		t.Fatal(err)
	}
	if _, err := r.m.Objects.Head(ctx, storage.ThumbKey("org_1", thumb)); err != nil || w != 320 || h != 240 || dur < 900 {
		t.Fatalf("thumbnail %v, %d×%d, %d ms", err, w, h, dur)
	}
	if _, err := r.m.Objects.Head(ctx, key); err == nil {
		t.Fatal("the uploaded copy was kept")
	}
	if len(r.ready) != 2 || r.ready[0] != "org_1" || r.ready[1] != "org_1" {
		t.Fatalf("screens told: %v", r.ready)
	}
	// Run again (a duplicate delivery): nothing to do.
	if err := r.process("med_1", key, 1); err != nil {
		t.Fatal(err)
	}
	if len(r.ready) != 2 {
		t.Fatalf("duplicate job notified screens again: %v", r.ready)
	}
}

// What is not a picture or video fails at once, with its reason, and is
// not retried.
func TestAFileThatIsNotMediaFails(t *testing.T) {
	r := newMediaRig(t)
	p := filepath.Join(t.TempDir(), "notes")
	if err := os.WriteFile(p, []byte("hello, not a video"), 0o600); err != nil {
		t.Fatal(err)
	}
	key := storage.UploadKey("org_1", "upl_2")
	r.upload(key, p)
	r.exec(`INSERT INTO media_assets (org_id, id, name, kind, status, size) VALUES ('org_1', 'med_2', 'Notes', 'video', 'processing', 1)`)
	if err := r.process("med_2", key, 1); err != nil {
		t.Fatalf("a refusal is not retried: %v", err)
	}
	if status, code, _, _ := r.media("med_2"); status != "failed" || code != media.ErrUnsupported {
		t.Fatalf("status %s, error %s", status, code)
	}
	if _, err := r.m.Objects.Head(context.Background(), key); err == nil {
		t.Fatal("the refused upload was kept")
	}
}

// A transient failure is retried until the last attempt, which fails the
// item.
func TestTransientFailuresAreRetriedThenFail(t *testing.T) {
	r := newMediaRig(t)
	r.exec(`INSERT INTO media_assets (org_id, id, name, kind, status, size) VALUES ('org_1', 'med_3', 'X', 'image', 'processing', 1)`)
	broken := *r.m
	broken.Objects, _ = storage.New(storage.Config{Endpoint: "http://127.0.0.1:1", Bucket: "b", AccessKey: "k", SecretKey: "s", PathStyle: true})
	rr := &mediaRig{t: t, pool: r.pool, m: &broken}
	if err := rr.process("med_3", "uploads/org_1/x", 1); err == nil {
		t.Fatal("storage being down was not retried")
	}
	if status, _, _, _ := r.media("med_3"); status != "processing" {
		t.Fatalf("failed before the last attempt: %s", status)
	}
	if err := rr.process("med_3", "uploads/org_1/x", 5); err != nil {
		t.Fatal(err)
	}
	if status, code, _, _ := r.media("med_3"); status != "failed" || code != media.ErrInternal {
		t.Fatalf("after the last attempt: %s %s", status, code)
	}
}

// A link is imported: fetched once, stored, processed like an upload. A
// picture small enough is shown as it is, from the original's own object.
func TestALinkIsImported(t *testing.T) {
	r := newMediaRig(t)
	png := ffmpegFixture(t, "-f", "lavfi", "-i", "color=c=green:size=200x100", "-frames:v", "1", "-f", "image2pipe", "-c:v", "png")
	body, _ := os.ReadFile(png) //nolint:gosec // G304: test fixture
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(body) }))
	defer srv.Close()
	r.exec(`INSERT INTO media_assets (org_id, id, name, kind, status, url) VALUES ('org_1', 'med_4', 'Logo', 'image', 'importing', $1)`, srv.URL+"/logo")
	w := &jobs.ImportMedia{Media: r.m}
	if err := w.Work(context.Background(), &river.Job[jobs.ImportMediaArgs]{
		JobRow: &rivertype.JobRow{Attempt: 1, MaxAttempts: 5}, Args: jobs.ImportMediaArgs{OrgID: "org_1", MediaID: "med_4"},
	}); err != nil {
		t.Fatal(err)
	}
	status, _, kind, sha := r.media("med_4")
	rends := r.renditions("med_4")
	if status != "ready" || kind != "image" || sha == nil || rends["image"] != *sha || rends["original"] != *sha {
		t.Fatalf("imported: %s %s %v", status, kind, rends)
	}
}

// A row from before P8 keeps being shown from its URL while its import is
// pending, and when the import fails.
func TestAnOldRowStaysShownWhenItsImportFails(t *testing.T) {
	r := newMediaRig(t)
	r.exec(`INSERT INTO media_assets (org_id, id, name, kind, status, url) VALUES ('org_1', 'med_5', 'Old', 'image', 'ready', 'data:text/plain,hello')`)
	w := &jobs.ImportMedia{Media: r.m}
	if err := w.Work(context.Background(), &river.Job[jobs.ImportMediaArgs]{
		JobRow: &rivertype.JobRow{Attempt: 1, MaxAttempts: 5}, Args: jobs.ImportMediaArgs{OrgID: "org_1", MediaID: "med_5"},
	}); err != nil {
		t.Fatal(err)
	}
	if status, code, _, sha := r.media("med_5"); status != "ready" || code != media.ErrUnsupported || sha != nil {
		t.Fatalf("old row after a failed import: %s %s %v", status, code, sha)
	}
}

// The sweep drops uploads nobody finished and stored files nothing names,
// and queues the import of old rows.
func TestTheMediaSweep(t *testing.T) {
	r := newMediaRig(t)
	ctx := context.Background()
	s := r.m.Objects
	uploadID, err := s.CreateMultipart(ctx, "uploads/org_1/upl_old", "image/png")
	if err != nil {
		t.Fatal(err)
	}
	r.exec(`INSERT INTO media_assets (org_id, id, name, kind, status) VALUES ('org_1', 'med_up', 'Up', 'image', 'uploading')`)
	r.exec(`INSERT INTO media_uploads (org_id, id, media_id, s3_upload_id, object_key, size, part_size, content_type, expires_at)
		VALUES ('org_1', 'upl_old', 'med_up', $1, 'uploads/org_1/upl_old', 10, 8388608, 'image/png', now() - interval '1 hour')`, uploadID)
	kept, gone := strings.Repeat("a", 64), strings.Repeat("b", 64)
	for _, k := range []string{storage.MediaKey("org_1", kept), storage.MediaKey("org_1", gone), storage.ThumbKey("org_1", gone)} {
		if err := s.Put(ctx, k, strings.NewReader("x"), 1, ""); err != nil {
			t.Fatal(err)
		}
	}
	r.exec(`INSERT INTO media_assets (org_id, id, name, kind, status, sha256) VALUES ('org_1', 'med_kept', 'K', 'image', 'ready', $1)`, kept)
	r.exec(`INSERT INTO media_renditions (org_id, media_id, profile, sha256, size, content_type) VALUES ('org_1', 'med_kept', 'original', $1, 1, 'image/png')`, kept)
	r.exec(`INSERT INTO media_assets (org_id, id, name, kind, status, url) VALUES ('org_1', 'med_old', 'Old', 'image', 'ready', 'https://cdn.test/a.png')`)

	queue, err := jobs.NewQueue(r.pool)
	if err != nil {
		t.Fatal(err)
	}
	r.m.OrphanGrace = -time.Hour // everything counts as old
	w := &jobs.MediaSweep{Media: r.m, Queue: queue}
	if err := w.Work(ctx, &river.Job[jobs.MediaSweepArgs]{}); err != nil {
		t.Fatal(err)
	}
	var uploads, items int
	_ = r.pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM media_uploads), (SELECT count(*) FROM media_assets WHERE id = 'med_up')`).Scan(&uploads, &items)
	if uploads != 0 || items != 0 {
		t.Fatalf("expired upload: %d rows, %d items left", uploads, items)
	}
	if _, err := s.Head(ctx, storage.MediaKey("org_1", kept)); err != nil {
		t.Fatalf("a named file was deleted: %v", err)
	}
	for _, k := range []string{storage.MediaKey("org_1", gone), storage.ThumbKey("org_1", gone)} {
		if _, err := s.Head(ctx, k); err == nil {
			t.Fatalf("%s: an unnamed file was kept", k)
		}
	}
	var queued int
	_ = r.pool.QueryRow(ctx, `SELECT count(*) FROM river_job WHERE kind = 'import_media' AND args->>'media_id' = 'med_old'`).Scan(&queued)
	if queued != 1 {
		t.Fatalf("old row import queued %d times", queued)
	}
}
