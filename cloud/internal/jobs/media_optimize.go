package jobs

import (
	"context"
	"errors"
	"io"
	"os"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"github.com/nexiq/signage/cloud/internal/media"
	"github.com/nexiq/signage/cloud/internal/storage"
	"github.com/nexiq/signage/cloud/internal/store/contentdb"
)

// OptimizeVideo720 adds the low-resolution file without changing a
// published asset's status or removing the files already cached on screens.
type OptimizeVideo720 struct {
	river.WorkerDefaults[OptimizeVideo720Args]
	*Media
}

func (*OptimizeVideo720) Timeout(*river.Job[OptimizeVideo720Args]) time.Duration {
	return 6 * time.Hour
}

func (w *OptimizeVideo720) Work(ctx context.Context, job *river.Job[OptimizeVideo720Args]) error {
	org, id := job.Args.OrgID, job.Args.MediaID
	var original string
	err := w.Store.Content(ctx, org, func(q *contentdb.Queries) error {
		asset, err := q.GetMedia(ctx, contentdb.GetMediaParams{OrgID: org, ID: id})
		if err != nil {
			return err
		}
		if asset.Status != "ready" || asset.Kind != "video" || asset.Sha256 == nil {
			return river.JobCancel(errors.New("a stored, ready video is required"))
		}
		done, err := has720(ctx, q, org, id)
		if err == nil && !done {
			original = *asset.Sha256
		}
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return river.JobCancel(err)
	}
	if err != nil || original == "" {
		return err
	}
	src, err := w.Tool.Temp()
	if err != nil {
		return err
	}
	defer os.Remove(src)
	if err := w.fetchVideo(ctx, org, original, src); err != nil {
		return err
	}
	info, err := w.Tool.Probe(ctx, src)
	if err != nil {
		return err
	}
	out, err := w.Tool.Video(ctx, src, info, media.ProfileH264720)
	if err != nil {
		return err
	}
	defer os.Remove(out.Path)
	sha, size, err := w.putHashed(ctx, org, out.Path, out.ContentType, storage.MediaKey)
	if err != nil {
		return err
	}
	added := false
	err = w.Store.Content(ctx, org, func(q *contentdb.Queries) error {
		asset, err := q.LockMedia(ctx, contentdb.LockMediaParams{OrgID: org, ID: id})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if asset.Status != "ready" || asset.Sha256 == nil || *asset.Sha256 != original {
			return nil
		}
		done, err := has720(ctx, q, org, id)
		if done || err != nil {
			return err
		}
		added = true
		return q.InsertRendition(ctx, contentdb.InsertRenditionParams{
			OrgID: org, MediaID: id, Profile: media.ProfileH264720, Sha256: sha, Size: size,
			ContentType: out.ContentType, Width: i32(out.Width), Height: i32(out.Height),
		})
	})
	if err == nil && added && w.Ready != nil {
		w.Ready(ctx, org)
	}
	return err
}

func has720(ctx context.Context, q *contentdb.Queries, org, id string) (bool, error) {
	rows, err := q.RenditionsForMedia(ctx, contentdb.RenditionsForMediaParams{OrgID: org, MediaIds: []string{id}})
	for _, row := range rows {
		if row.Profile == media.ProfileH264720 {
			return true, nil
		}
	}
	return false, err
}

func (w *OptimizeVideo720) fetchVideo(ctx context.Context, org, sha, path string) error {
	r, _, err := w.Objects.Get(ctx, storage.MediaKey(org, sha))
	if err != nil {
		return err
	}
	defer r.Close()
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_TRUNC, 0o600) //nolint:gosec // G304: media worker's temp file
	if err != nil {
		return err
	}
	size, err := io.Copy(f, io.LimitReader(r, MaxMediaBytes+1))
	if size > MaxMediaBytes {
		err = errors.Join(err, river.JobCancel(errors.New("stored video exceeds the media limit")))
	}
	return errors.Join(err, f.Close())
}
