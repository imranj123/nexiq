package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/nexiq/signage/cloud/internal/ids"
	"github.com/nexiq/signage/cloud/internal/storage"
	"github.com/nexiq/signage/cloud/internal/store"
	"github.com/nexiq/signage/cloud/internal/store/contentdb"
)

// Uploads go from the browser or phone straight to storage, in parts, on
// URLs the API signs: a 1 GB video never passes through the API. Completing
// the upload hands it to the media worker (content_media.go, internal/media).
const (
	// MaxUploadBytes is the largest file: what a screen's cache accepts too.
	MaxUploadBytes = 4 << 30
	minPartSize    = 8 << 20
	maxParts       = 10000
	partsPerCall   = 100
	uploadTTL      = 24 * time.Hour
	partURLTTL     = time.Hour
)

// partSizeFor keeps an upload within S3's 10,000 parts.
func partSizeFor(size int64) int64 {
	ps := int64(minPartSize)
	for (size+ps-1)/ps > maxParts {
		ps *= 2
	}
	return ps
}

func partCount(size, partSize int64) int32 { return int32((size + partSize - 1) / partSize) } //nolint:gosec // G115: at most 10,000

// partLen is the size of part n (1-based).
func partLen(size, partSize int64, n int32) int64 {
	if int64(n)*partSize <= size {
		return partSize
	}
	return size - int64(n-1)*partSize
}

func (s *server) needStorage() error {
	if s.objects == nil {
		return problem(http.StatusServiceUnavailable, CodeUnavailable, "Media storage is not set up on this server.")
	}
	return nil
}

type createdUpload struct {
	Body MediaUpload
}

// createMediaUpload starts an upload: a media item in `uploading`, and the
// first part URLs.
func (s *server) createMediaUpload(ctx context.Context, in *createIn[MediaUploadCreate]) (*createdUpload, error) {
	if err := s.needStorage(); err != nil {
		return nil, err
	}
	b := in.Body
	org := orgID(ctx)
	limit, err := s.store.StorageQuota(ctx, org)
	if err != nil {
		return nil, err
	}
	var used int64
	if err := s.content(ctx, func(q *contentdb.Queries) (err error) {
		used, err = q.OrgStorageBytes(ctx, contentdb.OrgStorageBytesParams{OrgID: org})
		return err
	}); err != nil {
		return nil, err
	}
	if limit >= 0 && used+b.Size > limit {
		return nil, problem(http.StatusRequestEntityTooLarge, CodeQuotaExceeded,
			fmt.Sprintf("This would take the organization's media past its %s allowance (%s used). Delete media nothing shows, or ask about a larger plan.",
				humanBytes(limit), humanBytes(used)))
	}

	uploadID := ids.New("upl")
	key := storage.UploadKey(org, uploadID)
	s3ID, err := s.objects.CreateMultipart(ctx, key, b.ContentType)
	if err != nil {
		return nil, err
	}
	partSize := partSizeFor(b.Size)
	tags := b.Tags
	if tags == nil {
		tags = []string{}
	}
	kind := "image"
	if strings.HasPrefix(b.ContentType, "video/") {
		kind = "video"
	}
	var m *contentdb.MediaAsset
	var u *contentdb.MediaUpload
	err = s.contentTx(ctx, func(_ *store.Store, q *contentdb.Queries) (err error) {
		m, err = q.InsertMedia(ctx, contentdb.InsertMediaParams{
			OrgID: org, ID: ids.New("med"), Name: strings.TrimSpace(b.Name), Kind: kind, Size: b.Size, Tags: tags,
			FolderID: optID(b.FolderID), Status: "uploading", ContentType: &b.ContentType, CreatedBy: callerUserID(ctx),
		})
		if err != nil {
			return err
		}
		u, err = q.InsertMediaUpload(ctx, contentdb.InsertMediaUploadParams{
			OrgID: org, ID: uploadID, MediaID: m.ID, S3UploadID: s3ID, ObjectKey: key, Size: b.Size,
			PartSize: partSize, ContentType: b.ContentType, CreatedBy: callerUserID(ctx), ExpiresAt: time.Now().Add(uploadTTL),
		})
		return err
	})
	if err != nil {
		_ = s.objects.AbortMultipart(context.WithoutCancel(ctx), key, s3ID)
		return nil, err
	}
	count := partCount(b.Size, partSize)
	parts, err := s.signParts(ctx, mediaMultipart(u), 1, min(count, partsPerCall))
	if err != nil {
		return nil, err
	}
	return &createdUpload{Body: MediaUpload{
		ID: u.ID, Media: s.mediaOut(ctx, m, nil), PartSize: partSize, PartCount: count, Parts: parts,
		ExpiresAt: rfc3339(u.ExpiresAt),
	}}, nil
}

// multipart is an upload in progress to storage: media's or an OS
// release's.
type multipart struct {
	Key, UploadID  string
	Size, PartSize int64
}

func mediaMultipart(u *contentdb.MediaUpload) multipart {
	return multipart{Key: u.ObjectKey, UploadID: u.S3UploadID, Size: u.Size, PartSize: u.PartSize}
}

func (s *server) signParts(ctx context.Context, u multipart, from, to int32) ([]UploadPartURL, error) {
	out := make([]UploadPartURL, 0, to-from+1)
	for n := from; n <= to; n++ {
		size := partLen(u.Size, u.PartSize, n)
		url, err := s.objects.PresignPart(ctx, u.Key, u.UploadID, n, size, partURLTTL)
		if err != nil {
			return nil, err
		}
		out = append(out, UploadPartURL{Number: n, URL: url, Size: size})
	}
	return out, nil
}

// liveUpload loads an upload of the caller's organization that has not
// expired.
func liveUpload(ctx context.Context, q *contentdb.Queries, id string, lock bool) (*contentdb.MediaUpload, error) {
	var u *contentdb.MediaUpload
	var err error
	if lock {
		u, err = q.LockMediaUpload(ctx, contentdb.LockMediaUploadParams{OrgID: orgID(ctx), ID: id})
	} else {
		u, err = q.GetMediaUpload(ctx, contentdb.GetMediaUploadParams{OrgID: orgID(ctx), ID: id})
	}
	if err != nil {
		return nil, found(err, "The upload")
	}
	if time.Now().After(u.ExpiresAt) {
		return nil, problem(http.StatusNotFound, CodeNotFound, "The upload expired. Start it again.")
	}
	return u, nil
}

type uploadPartsIn struct {
	ID   string `path:"id" maxLength:"128"`
	Body UploadPartsRequest
}

// signUploadParts signs more part URLs.
func (s *server) signUploadParts(ctx context.Context, in *uploadPartsIn) (*struct{ Body UploadParts }, error) {
	if err := s.needStorage(); err != nil {
		return nil, err
	}
	var u *contentdb.MediaUpload
	if err := s.content(ctx, func(q *contentdb.Queries) (err error) {
		u, err = liveUpload(ctx, q, in.ID, false)
		return err
	}); err != nil {
		return nil, err
	}
	count := partCount(u.Size, u.PartSize)
	from, to := in.Body.From, in.Body.To
	if from > to || to > count || to-from >= partsPerCall {
		return nil, problem(http.StatusBadRequest, CodeValidation,
			fmt.Sprintf("Ask for parts from 1 to %d, at most %d at a time.", count, partsPerCall))
	}
	parts, err := s.signParts(ctx, mediaMultipart(u), from, to)
	if err != nil {
		return nil, err
	}
	return &struct{ Body UploadParts }{Body: UploadParts{Parts: parts}}, nil
}

type uploadCompleteIn struct {
	ID   string `path:"id" maxLength:"128"`
	Body UploadComplete
}

// completeMediaUpload checks every part arrived whole, joins them, and
// hands the file to the media worker.
func (s *server) completeMediaUpload(ctx context.Context, in *uploadCompleteIn) (*bodyOut[MediaAsset], error) {
	if err := s.needStorage(); err != nil {
		return nil, err
	}
	var m *contentdb.MediaAsset
	err := s.contentTx(ctx, func(tx *store.Store, q *contentdb.Queries) error {
		u, err := liveUpload(ctx, q, in.ID, true)
		if err != nil {
			return err
		}
		if err := s.joinParts(ctx, mediaMultipart(u), in.Body.Parts); err != nil {
			return err
		}
		if m, err = q.SetMediaStatus(ctx, contentdb.SetMediaStatusParams{OrgID: u.OrgID, ID: u.MediaID, Status: "processing"}); err != nil {
			return found(err, "The media asset")
		}
		if _, err := q.DeleteMediaUpload(ctx, contentdb.DeleteMediaUploadParams{OrgID: u.OrgID, ID: u.ID}); err != nil {
			return err
		}
		if err := s.media.ProcessMedia(ctx, tx, m.OrgID, m.ID, u.ObjectKey); err != nil {
			return err
		}
		return s.auditIn(ctx, tx, u.OrgID, "media.created", "media", m.ID, map[string]any{"name": m.Name, "kind": m.Kind, "size": m.Size})
	})
	if err != nil {
		return nil, err
	}
	return withETag(s.mediaOut(ctx, m, nil), m.Version), nil
}

// joinParts completes the multipart upload once every part is there at its
// size with the ETag the client reports. Completing again after a
// completion the database did not record finds the object already whole.
func (s *server) joinParts(ctx context.Context, u multipart, sent []CompletedPart) error {
	count := partCount(u.Size, u.PartSize)
	bad := func(detail string) error { return problem(http.StatusBadRequest, CodeUploadIncomplete, detail) }
	if int32(len(sent)) != count { //nolint:gosec // G115: at most 10,000 (maxItems)
		return bad(fmt.Sprintf("The upload has %d parts; %d were listed.", count, len(sent)))
	}
	for i, p := range sent {
		if p.Number != int32(i+1) { //nolint:gosec // G115: as above
			return bad("List the parts in order, each once, from 1.")
		}
	}
	stored, err := s.objects.ListParts(ctx, u.Key, u.UploadID)
	if errors.Is(err, storage.ErrNotFound) {
		if o, herr := s.objects.Head(ctx, u.Key); herr == nil && o.Size == u.Size {
			return nil
		}
		return problem(http.StatusNotFound, CodeNotFound, "The upload is gone. Start it again.")
	}
	if err != nil {
		return err
	}
	if int32(len(stored)) != count { //nolint:gosec // G115: as above
		return bad(fmt.Sprintf("%d of %d parts have arrived. Send the rest, then complete the upload.", len(stored), count))
	}
	parts := make([]storage.Part, count)
	for i, p := range stored {
		n := int32(i + 1) //nolint:gosec // G115: as above
		want := partLen(u.Size, u.PartSize, n)
		if p.Number != n || p.Size != want {
			return bad(fmt.Sprintf("Part %d has %d bytes; it should have %d. Send it again.", n, p.Size, want))
		}
		if unquote(p.ETag) != unquote(sent[i].ETag) {
			return bad(fmt.Sprintf("Part %d is not the one that arrived (its ETag differs). Send it again.", n))
		}
		parts[i] = storage.Part{Number: n, ETag: p.ETag}
	}
	if err := s.objects.CompleteMultipart(ctx, u.Key, u.UploadID, parts); err != nil {
		return err
	}
	o, err := s.objects.Head(ctx, u.Key)
	if err != nil {
		return err
	}
	if o.Size != u.Size {
		return bad(fmt.Sprintf("The file has %d bytes; %d were announced.", o.Size, u.Size))
	}
	return nil
}

func unquote(etag string) string { return strings.Trim(strings.TrimSpace(etag), `"`) }

// abortMediaUpload drops an upload and the media item waiting for it.
func (s *server) abortMediaUpload(ctx context.Context, in *idInput) (*struct{}, error) {
	var u *contentdb.MediaUpload
	err := s.contentTx(ctx, func(_ *store.Store, q *contentdb.Queries) (err error) {
		if u, err = q.LockMediaUpload(ctx, contentdb.LockMediaUploadParams{OrgID: orgID(ctx), ID: in.ID}); err != nil {
			return found(err, "The upload")
		}
		// The item goes with it, and its upload row by cascade.
		_, err = q.DeleteMedia(ctx, contentdb.DeleteMediaParams{OrgID: u.OrgID, ID: u.MediaID})
		return err
	})
	if err != nil {
		return nil, err
	}
	s.abortUpload(ctx, u)
	return nil, nil
}

// abortUpload drops a multipart upload in storage; storage's lifecycle rule
// catches any this misses.
func (s *server) abortUpload(ctx context.Context, u *contentdb.MediaUpload) {
	if s.objects == nil {
		return
	}
	if err := s.objects.AbortMultipart(context.WithoutCancel(ctx), u.ObjectKey, u.S3UploadID); err != nil {
		s.log.WarnContext(ctx, "abort upload", "upload", u.ID, "err", err)
	}
}

// humanBytes writes n as "20 GB" or "512 MB".
func humanBytes(n int64) string {
	const unit = 1 << 10
	if n < unit {
		return fmt.Sprintf("%d bytes", n)
	}
	div, exp := int64(unit), 0
	for m := n / unit; m >= unit && exp < 4; m /= unit {
		div *= unit
		exp++
	}
	v := float64(n) / float64(div)
	suffix := [...]string{"KB", "MB", "GB", "TB", "PB"}[exp]
	if v == float64(int64(v)) {
		return fmt.Sprintf("%d %s", int64(v), suffix)
	}
	return fmt.Sprintf("%.1f %s", v, suffix)
}
