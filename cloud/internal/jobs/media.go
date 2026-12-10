package jobs

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/nexiq/signage/cloud/internal/media"
	"github.com/nexiq/signage/cloud/internal/storage"
	"github.com/nexiq/signage/cloud/internal/store"
	"github.com/nexiq/signage/cloud/internal/store/contentdb"
)

// MaxMediaBytes is the largest original the worker takes: the upload limit.
const MaxMediaBytes = 4 << 30

// Media is what the media worker needs: `nexiq-cloud media-worker`, the
// only process with ffmpeg.
type Media struct {
	Store   *store.Store
	Objects *storage.Store
	Tool    *media.Tool
	Fetch   *media.Fetcher
	// Scan checks originals with ClamAV; nil skips it.
	Scan *media.Scanner
	// Ready tells the screens of an organization that media changed (the
	// manifest notifier); nil does nothing.
	Ready func(ctx context.Context, orgID string)
	Log   *slog.Logger
	// OrphanGrace overrides how old an unnamed stored file must be before
	// the sweep deletes it (tests).
	OrphanGrace time.Duration
}

// ProcessMedia checks, hashes and converts an uploaded original.
type ProcessMedia struct {
	river.WorkerDefaults[ProcessMediaArgs]
	*Media
}

// Timeout implements river.Worker: a long video on a busy node.
func (*ProcessMedia) Timeout(*river.Job[ProcessMediaArgs]) time.Duration { return 6 * time.Hour }

// Work implements river.Worker.
func (w *ProcessMedia) Work(ctx context.Context, job *river.Job[ProcessMediaArgs]) error {
	a := job.Args
	return w.run(ctx, job.JobRow, a.OrgID, a.MediaID, a.SourceKey, func(m *contentdb.MediaAsset) bool {
		return m.Status == "processing"
	}, func(ctx context.Context, _ *contentdb.MediaAsset, dst io.Writer) (int64, error) {
		r, _, err := w.Objects.Get(ctx, a.SourceKey)
		if errors.Is(err, storage.ErrNotFound) {
			return 0, &media.Refusal{Code: media.ErrUnreadable, Detail: "the uploaded file is gone"}
		}
		if err != nil {
			return 0, err
		}
		defer func() { _ = r.Close() }()
		return io.Copy(dst, io.LimitReader(r, MaxMediaBytes+1))
	})
}

// ImportMedia fetches a media item's URL into storage, then processes it:
// media added by link, and rows from before P8 (inline data: URLs).
type ImportMedia struct {
	river.WorkerDefaults[ImportMediaArgs]
	*Media
}

// Timeout implements river.Worker.
func (*ImportMedia) Timeout(*river.Job[ImportMediaArgs]) time.Duration { return 6 * time.Hour }

// Work implements river.Worker.
func (w *ImportMedia) Work(ctx context.Context, job *river.Job[ImportMediaArgs]) error {
	a := job.Args
	return w.run(ctx, job.JobRow, a.OrgID, a.MediaID, "", func(m *contentdb.MediaAsset) bool {
		return m.Url != "" && (m.Status == "importing" || (m.Status == "ready" && m.Sha256 == nil))
	}, func(ctx context.Context, m *contentdb.MediaAsset, dst io.Writer) (int64, error) {
		return w.Fetch.Fetch(ctx, m.Url, dst)
	})
}

type fetchFunc func(ctx context.Context, m *contentdb.MediaAsset, dst io.Writer) (int64, error)

// run is the pipeline both jobs share: load, fetch while hashing, then
// store. A refusal (not a picture, too large, infected) fails the item at
// once; anything else is retried, and fails the item on the last attempt.
func (w *Media) run(ctx context.Context, job *rivertype.JobRow, orgID, mediaID, sourceKey string,
	wanted func(*contentdb.MediaAsset) bool, fetch fetchFunc,
) error {
	log := w.Log.With("org", orgID, "media", mediaID, "job", job.ID)
	var m *contentdb.MediaAsset
	err := w.Store.Content(ctx, orgID, func(q *contentdb.Queries) (err error) {
		m, err = q.GetMedia(ctx, contentdb.GetMediaParams{OrgID: orgID, ID: mediaID})
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		w.dropSource(ctx, sourceKey) // deleted meanwhile
		return nil
	}
	if err != nil {
		return err
	}
	if !wanted(m) {
		return nil // done already, or changed since
	}
	err = w.store(ctx, m, sourceKey, fetch)
	if err == nil {
		log.InfoContext(ctx, "media ready")
		return nil
	}
	code, refused := media.RefusalCode(err)
	if !refused {
		if job.Attempt < job.MaxAttempts {
			return err
		}
		code = media.ErrInternal
	}
	log.WarnContext(ctx, "media failed", "reason", code, "err", err)
	if ferr := w.Store.Content(ctx, orgID, func(q *contentdb.Queries) error {
		return q.MarkMediaFailed(ctx, contentdb.MarkMediaFailedParams{OrgID: orgID, ID: mediaID, Error: &code})
	}); ferr != nil {
		return ferr
	}
	w.dropSource(ctx, sourceKey)
	return nil
}

// store fetches the original, checks it, makes the renditions and records
// them.
func (w *Media) store(ctx context.Context, m *contentdb.MediaAsset, sourceKey string, fetch fetchFunc) error {
	var temps []string
	defer func() {
		for _, p := range temps {
			_ = os.Remove(p)
		}
	}()
	src, err := w.Tool.Temp()
	if err != nil {
		return err
	}
	temps = append(temps, src)
	f, err := os.OpenFile(src, os.O_WRONLY|os.O_TRUNC, 0o600) //nolint:gosec // G304: our own temp file
	if err != nil {
		return err
	}
	h := sha256.New()
	size, err := fetch(ctx, m, io.MultiWriter(f, h))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	if size > MaxMediaBytes {
		return &media.Refusal{Code: media.ErrTooLarge, Detail: fmt.Sprintf("%d bytes", size)}
	}
	if size == 0 {
		return &media.Refusal{Code: media.ErrUnreadable, Detail: "an empty file"}
	}
	sum := hex.EncodeToString(h.Sum(nil))

	if w.Scan != nil {
		if err := scanFile(ctx, w.Scan, src); err != nil {
			return err
		}
	}
	info, err := w.Tool.Probe(ctx, src)
	if err != nil {
		return err
	}

	org := m.OrgID
	// The original, by its checksum.
	if sourceKey != "" {
		err = w.Objects.Copy(ctx, sourceKey, storage.MediaKey(org, sum), info.ContentType)
	} else {
		err = w.putFile(ctx, storage.MediaKey(org, sum), src, info.ContentType)
	}
	if err != nil {
		return err
	}
	rends := []contentdb.InsertRenditionParams{{
		OrgID: org, MediaID: m.ID, Profile: "original", Sha256: sum, Size: size, ContentType: info.ContentType,
		Width: i32(info.Width), Height: i32(info.Height),
	}}
	addFile := func(profile string, out media.Output) error {
		temps = append(temps, out.Path)
		sha, n, err := w.putHashed(ctx, org, out.Path, out.ContentType, storage.MediaKey)
		if err != nil {
			return err
		}
		rends = append(rends, contentdb.InsertRenditionParams{
			OrgID: org, MediaID: m.ID, Profile: profile, Sha256: sha, Size: n, ContentType: out.ContentType,
			Width: i32(out.Width), Height: i32(out.Height),
		})
		return nil
	}
	switch info.Kind {
	case "image":
		out, made, err := w.Tool.Image(ctx, src, info)
		if err != nil {
			return err
		}
		if made {
			err = addFile("image", out)
		} else {
			// Shown as it is: the same object as the original.
			r := rends[0]
			r.Profile = "image"
			rends = append(rends, r)
		}
		if err != nil {
			return err
		}
	case "video":
		for _, p := range []string{media.ProfileH264, media.ProfileH264720, media.ProfileHEVC} {
			out, err := w.Tool.Video(ctx, src, info, p)
			if err != nil {
				return err
			}
			if err := addFile(p, out); err != nil {
				return err
			}
		}
	}
	thumb, err := w.Tool.Thumbnail(ctx, src, info)
	if err != nil {
		return err
	}
	temps = append(temps, thumb)
	thumbSum, _, err := w.putHashed(ctx, org, thumb, "image/jpeg", storage.ThumbKey)
	if err != nil {
		return err
	}

	var dur *int64
	if info.Kind == "video" {
		dur = &info.DurationMs
	}
	err = w.Store.Content(ctx, org, func(q *contentdb.Queries) error {
		if err := q.DeleteRenditions(ctx, contentdb.DeleteRenditionsParams{OrgID: org, MediaID: m.ID}); err != nil {
			return err
		}
		for _, r := range rends {
			if err := q.InsertRendition(ctx, r); err != nil {
				return err
			}
		}
		_, err := q.MarkMediaReady(ctx, contentdb.MarkMediaReadyParams{
			OrgID: org, ID: m.ID, Kind: info.Kind, Sha256: &sum, ContentType: &info.ContentType, Size: size,
			Width: i32(info.Width), Height: i32(info.Height), DurationMs: dur, ThumbSha256: &thumbSum,
		})
		return err
	})
	if err != nil {
		return err
	}
	w.dropSource(ctx, sourceKey)
	if w.Ready != nil {
		w.Ready(ctx, org)
	}
	return nil
}

// putHashed stores a file under key(org, its checksum).
func (w *Media) putHashed(ctx context.Context, org, path, contentType string, key func(org, sha string) string) (string, int64, error) {
	f, err := os.Open(path) //nolint:gosec // G304: our own temp file
	if err != nil {
		return "", 0, err
	}
	h := sha256.New()
	n, err := io.Copy(h, f)
	_ = f.Close()
	if err != nil {
		return "", 0, err
	}
	sum := hex.EncodeToString(h.Sum(nil))
	return sum, n, w.putFile(ctx, key(org, sum), path, contentType)
}

func (w *Media) putFile(ctx context.Context, key, path, contentType string) error {
	f, err := os.Open(path) //nolint:gosec // G304: our own temp file
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	st, err := f.Stat()
	if err != nil {
		return err
	}
	return w.Objects.Put(ctx, key, f, st.Size(), contentType)
}

// dropSource removes an uploaded file once it is stored (or refused).
func (w *Media) dropSource(ctx context.Context, key string) {
	if key == "" {
		return
	}
	if err := w.Objects.Delete(context.WithoutCancel(ctx), key); err != nil {
		w.Log.WarnContext(ctx, "delete uploaded file", "key", key, "err", err)
	}
}

func scanFile(ctx context.Context, s *media.Scanner, path string) error {
	f, err := os.Open(path) //nolint:gosec // G304: our own temp file
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	return s.Scan(ctx, f)
}

func i32(n int) *int32 {
	if n <= 0 {
		return nil
	}
	v := int32(min(n, 1<<30)) //nolint:gosec // G115: bounded
	return &v
}

// ---- the sweep ------------------------------------------------------------------

// MediaSweepArgs is the media worker's periodic housekeeping.
type MediaSweepArgs struct{}

// Kind implements river.JobArgs.
func (MediaSweepArgs) Kind() string { return "media_sweep" }

// InsertOpts implements river.JobArgsWithInsertOpts: the media worker's queue.
// One waits at a time, even while no media worker runs.
func (MediaSweepArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: QueueMedia, UniqueOpts: oncePending}
}

const (
	mediaSweepEvery = time.Hour
	// orphanGrace keeps a stored file nothing names yet: the worker writes
	// files before the row that names them.
	orphanGrace = 24 * time.Hour
)

// MediaSweep aborts uploads nobody finished, queues the import of rows from
// before P8, and deletes stored files no row names any more.
type MediaSweep struct {
	river.WorkerDefaults[MediaSweepArgs]
	*Media
	Queue *Queue
}

// Work implements river.Worker.
func (w *MediaSweep) Work(ctx context.Context, _ *river.Job[MediaSweepArgs]) error {
	var expired []*contentdb.MediaUpload
	var legacy []*contentdb.LegacyMediaRow
	if err := w.Store.PlatformContent(ctx, func(q *contentdb.Queries) (err error) {
		if expired, err = q.ExpiredUploads(ctx, contentdb.ExpiredUploadsParams{Lim: 500}); err != nil {
			return err
		}
		legacy, err = q.LegacyMedia(ctx, contentdb.LegacyMediaParams{Lim: 500})
		return err
	}); err != nil {
		return err
	}
	for _, u := range expired {
		if err := w.Objects.AbortMultipart(ctx, u.ObjectKey, u.S3UploadID); err != nil {
			return err
		}
		if err := w.Store.Content(ctx, u.OrgID, func(q *contentdb.Queries) error {
			_, err := q.DeleteMedia(ctx, contentdb.DeleteMediaParams{OrgID: u.OrgID, ID: u.MediaID})
			return err
		}); err != nil {
			return err
		}
	}
	for _, m := range legacy {
		if err := w.Queue.ImportMedia(ctx, w.Store, m.OrgID, m.ID); err != nil {
			return err
		}
	}
	orphans, err := w.sweepOrphans(ctx)
	if err != nil {
		return err
	}
	w.Log.InfoContext(ctx, "media sweep done", "expired_uploads", len(expired), "imports_queued", len(legacy), "orphans_deleted", orphans)
	return nil
}

// sweepOrphans deletes stored files (media/, thumbs/) no row names, and
// uploads nobody processed, once they are past orphanGrace.
func (w *Media) sweepOrphans(ctx context.Context) (int, error) {
	grace := orphanGrace
	if w.OrphanGrace != 0 {
		grace = w.OrphanGrace
	}
	cutoff := time.Now().Add(-grace)
	named := map[string]map[string]bool{} // org -> sha256
	referenced := func(org, sha string) (bool, error) {
		if named[org] == nil {
			var shas []string
			if err := w.Store.Content(ctx, org, func(q *contentdb.Queries) (err error) {
				shas, err = q.ReferencedMedia(ctx, contentdb.ReferencedMediaParams{OrgID: org})
				return err
			}); err != nil {
				return false, err
			}
			named[org] = map[string]bool{}
			for _, s := range shas {
				named[org][s] = true
			}
		}
		return named[org][sha], nil
	}
	var doomed []string
	for _, prefix := range []string{"media/", "thumbs/", "uploads/"} {
		err := w.Objects.List(ctx, prefix, func(o storage.Object) error {
			if o.LastModified.After(cutoff) {
				return nil
			}
			parts := strings.Split(strings.TrimPrefix(o.Key, prefix), "/")
			if len(parts) != 2 {
				return nil
			}
			if prefix == "uploads/" {
				// A finished upload is copied and deleted within hours; one a
				// day old was abandoned (its row expired) or never processed.
				doomed = append(doomed, o.Key)
				return nil
			}
			ok, err := referenced(parts[0], strings.TrimSuffix(parts[1], ".jpg"))
			if err != nil || ok {
				return err
			}
			doomed = append(doomed, o.Key)
			return nil
		})
		if err != nil {
			return 0, err
		}
	}
	return len(doomed), w.Objects.Delete(ctx, doomed...)
}
