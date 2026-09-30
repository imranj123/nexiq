package api

import (
	"context"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/nexiq/signage/cloud/internal/ids"
	"github.com/nexiq/signage/cloud/internal/storage"
	"github.com/nexiq/signage/cloud/internal/store"
	"github.com/nexiq/signage/cloud/internal/store/contentdb"
)

// ── Folders ──────────────────────────────────────────────────────────

func toFolder(f *contentdb.Folder) Folder {
	return Folder{ID: f.ID, Name: f.Name, Version: f.Version, CreatedAt: rfc3339(f.CreatedAt), UpdatedAt: rfc3339(f.UpdatedAt)}
}

func (s *server) listFolders(ctx context.Context, in *PageParams) (*PageOutput[Folder], error) {
	at, after, limit, err := timeCursor(*in)
	if err != nil {
		return nil, err
	}
	var rows []*contentdb.Folder
	err = s.content(ctx, func(q *contentdb.Queries) (err error) {
		rows, err = q.ListFolders(ctx, contentdb.ListFoldersParams{OrgID: orgID(ctx), AfterAt: at, AfterID: after, Lim: int32(limit + 1)}) //nolint:gosec // G115: limit ≤ 500
		return err
	})
	if err != nil {
		return nil, err
	}
	rows, next := pageRows(rows, limit, func(r *contentdb.Folder) (time.Time, string) { return r.UpdatedAt, r.ID })
	out := make([]Folder, len(rows))
	for i, r := range rows {
		out[i] = toFolder(r)
	}
	return pageOf(out, next), nil
}

func (s *server) getFolder(ctx context.Context, in *idInput) (*bodyOut[Folder], error) {
	var f *contentdb.Folder
	err := s.content(ctx, func(q *contentdb.Queries) (err error) {
		f, err = q.GetFolder(ctx, contentdb.GetFolderParams{OrgID: orgID(ctx), ID: in.ID})
		return found(err, "The folder")
	})
	if err != nil {
		return nil, err
	}
	return withETag(toFolder(f), f.Version), nil
}

func (s *server) createFolder(ctx context.Context, in *createIn[FolderWrite]) (*bodyOut[Folder], error) {
	var f *contentdb.Folder
	err := s.contentTx(ctx, func(tx *store.Store, q *contentdb.Queries) (err error) {
		if f, err = q.InsertFolder(ctx, contentdb.InsertFolderParams{OrgID: orgID(ctx), ID: ids.New("fld"), Name: strings.TrimSpace(in.Body.Name)}); err != nil {
			return err
		}
		return s.auditIn(ctx, tx, orgID(ctx), "folder.created", "folder", f.ID, map[string]any{"name": f.Name})
	})
	if err != nil {
		return nil, err
	}
	return withETag(toFolder(f), f.Version), nil
}

func (s *server) updateFolder(ctx context.Context, in *patchIn[FolderWrite]) (*bodyOut[Folder], error) {
	var f *contentdb.Folder
	err := s.contentTx(ctx, func(tx *store.Store, q *contentdb.Queries) error {
		cur, err := q.LockFolder(ctx, contentdb.LockFolderParams{OrgID: orgID(ctx), ID: in.ID})
		if err != nil {
			return found(err, "The folder")
		}
		if err := in.check(cur.Version); err != nil {
			return err
		}
		if f, err = q.UpdateFolder(ctx, contentdb.UpdateFolderParams{OrgID: orgID(ctx), ID: in.ID, Name: strings.TrimSpace(in.Body.Name)}); err != nil {
			return err
		}
		return s.auditIn(ctx, tx, orgID(ctx), "folder.updated", "folder", f.ID, map[string]any{"name": f.Name})
	})
	if err != nil {
		return nil, err
	}
	return withETag(toFolder(f), f.Version), nil
}

// deleteFolder removes a folder; what was in it moves to the top level
// (the foreign key sets folder_id to null), so no media a playlist shows
// goes with it.
func (s *server) deleteFolder(ctx context.Context, in *idMatchInput) (*struct{}, error) {
	return nil, s.contentTx(ctx, func(tx *store.Store, q *contentdb.Queries) error {
		cur, err := q.LockFolder(ctx, contentdb.LockFolderParams{OrgID: orgID(ctx), ID: in.ID})
		if err != nil {
			return found(err, "The folder")
		}
		if err := in.check(cur.Version); err != nil {
			return err
		}
		if err := gone("The folder")(q.DeleteFolder(ctx, contentdb.DeleteFolderParams{OrgID: orgID(ctx), ID: in.ID})); err != nil {
			return err
		}
		return s.auditIn(ctx, tx, orgID(ctx), "folder.deleted", "folder", in.ID, map[string]any{"name": cur.Name})
	})
}

// ── Media ────────────────────────────────────────────────────────────

// viewTTL is how long the consoles' links to stored files stay valid.
const viewTTL = time.Hour

// mediaOut is m as clients see it, with links to view its stored files.
func (s *server) mediaOut(ctx context.Context, m *contentdb.MediaAsset, rends []*contentdb.MediaRendition) MediaAsset {
	out := MediaAsset{
		ID: m.ID, Name: m.Name, Kind: m.Kind, Status: m.Status, Error: m.Error, URL: m.Url, Size: m.Size,
		ContentType: m.ContentType, Width: m.Width, Height: m.Height, DurationMs: m.DurationMs, SHA256: m.Sha256,
		Renditions: []MediaRendition{}, Tags: m.Tags, FolderID: m.FolderID,
		Version: m.Version, CreatedAt: rfc3339(m.CreatedAt), UpdatedAt: rfc3339(m.UpdatedAt),
	}
	by := map[string]*contentdb.MediaRendition{}
	for _, r := range rends {
		by[r.Profile] = r
		out.Renditions = append(out.Renditions, MediaRendition{Profile: r.Profile, Size: r.Size, Width: r.Width, Height: r.Height})
	}
	if s.objects == nil {
		return out
	}
	// What a console shows: what screens are sent, else the original.
	want := []string{"image", "original"}
	if m.Kind == "video" {
		want = []string{"h264", "original"}
	}
	for _, p := range want {
		if r := by[p]; r != nil {
			if u, err := s.objects.PresignGet(ctx, storage.MediaKey(m.OrgID, r.Sha256), viewTTL, ""); err == nil {
				out.URL = u
			}
			break
		}
	}
	if m.ThumbSha256 != nil {
		if u, err := s.objects.PresignGet(ctx, storage.ThumbKey(m.OrgID, *m.ThumbSha256), viewTTL, ""); err == nil {
			out.ThumbnailURL = u
		}
	}
	return out
}

// renditionsOf loads the renditions of ms, by media id.
func renditionsOf(ctx context.Context, q *contentdb.Queries, ms ...*contentdb.MediaAsset) (map[string][]*contentdb.MediaRendition, error) {
	out := map[string][]*contentdb.MediaRendition{}
	if len(ms) == 0 {
		return out, nil
	}
	ids := make([]string, len(ms))
	for i, m := range ms {
		ids[i] = m.ID
	}
	rows, err := q.RenditionsForMedia(ctx, contentdb.RenditionsForMediaParams{OrgID: ms[0].OrgID, MediaIds: ids})
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		out[r.MediaID] = append(out[r.MediaID], r)
	}
	return out, nil
}

var videoURL = regexp.MustCompile(`(?i)(\.(mp4|webm|mov|m4v|mkv)([?#]|$))|^data:video/`)

// mediaKind is the kind a request names, or the one its URL suggests.
func mediaKind(kind, url string) string {
	if kind != "" {
		return kind
	}
	if videoURL.MatchString(url) {
		return "video"
	}
	return "image"
}

func (s *server) listMedia(ctx context.Context, in *PageParams) (*PageOutput[MediaAsset], error) {
	at, after, limit, err := timeCursor(*in)
	if err != nil {
		return nil, err
	}
	var rows []*contentdb.MediaAsset
	var rends map[string][]*contentdb.MediaRendition
	err = s.content(ctx, func(q *contentdb.Queries) (err error) {
		rows, err = q.ListMedia(ctx, contentdb.ListMediaParams{OrgID: orgID(ctx), AfterAt: at, AfterID: after, Lim: int32(limit + 1)}) //nolint:gosec // G115: limit ≤ 500
		if err != nil {
			return err
		}
		rends, err = renditionsOf(ctx, q, rows...)
		return err
	})
	if err != nil {
		return nil, err
	}
	rows, next := pageRows(rows, limit, func(r *contentdb.MediaAsset) (time.Time, string) { return r.UpdatedAt, r.ID })
	out := make([]MediaAsset, len(rows))
	for i, r := range rows {
		out[i] = s.mediaOut(ctx, r, rends[r.ID])
	}
	return pageOf(out, next), nil
}

func (s *server) getMedia(ctx context.Context, in *idInput) (*bodyOut[MediaAsset], error) {
	m, rends, err := s.loadMedia(ctx, in.ID)
	if err != nil {
		return nil, err
	}
	return withETag(s.mediaOut(ctx, m, rends), m.Version), nil
}

func (s *server) loadMedia(ctx context.Context, id string) (m *contentdb.MediaAsset, rends []*contentdb.MediaRendition, err error) {
	err = s.content(ctx, func(q *contentdb.Queries) error {
		if m, err = q.GetMedia(ctx, contentdb.GetMediaParams{OrgID: orgID(ctx), ID: id}); err != nil {
			return found(err, "The media asset")
		}
		by, err := renditionsOf(ctx, q, m)
		rends = by[m.ID]
		return err
	})
	return m, rends, err
}

// createMedia adds media from a URL. The cloud imports it: the media worker
// fetches it once and stores it, and screens get the stored copy, never the
// URL. A data: URL (from older app builds) is imported the same way.
func (s *server) createMedia(ctx context.Context, in *createIn[MediaCreate]) (*bodyOut[MediaAsset], error) {
	b := in.Body
	u := strings.TrimSpace(b.URL)
	lower := strings.ToLower(u)
	if !strings.HasPrefix(lower, "https://") && !strings.HasPrefix(lower, "http://") && !strings.HasPrefix(lower, "data:") {
		return nil, problem(http.StatusBadRequest, CodeValidation, "The URL must start with https:// or http://.")
	}
	tags := b.Tags
	if tags == nil {
		tags = []string{}
	}
	var m *contentdb.MediaAsset
	err := s.contentTx(ctx, func(tx *store.Store, q *contentdb.Queries) (err error) {
		m, err = q.InsertMedia(ctx, contentdb.InsertMediaParams{
			OrgID: orgID(ctx), ID: ids.New("med"), Name: strings.TrimSpace(b.Name), Kind: mediaKind(b.Kind, u),
			Url: u, Size: b.Size, Tags: tags, FolderID: optID(b.FolderID), Status: "importing", CreatedBy: callerUserID(ctx),
		})
		if err != nil {
			return err
		}
		if err := s.media.ImportMedia(ctx, tx, m.OrgID, m.ID); err != nil {
			return err
		}
		return s.auditIn(ctx, tx, orgID(ctx), "media.created", "media", m.ID, map[string]any{"name": m.Name, "kind": m.Kind, "imported": true})
	})
	if err != nil {
		return nil, err
	}
	return withETag(s.mediaOut(ctx, m, nil), m.Version), nil
}

// callerUserID is the signed-in user's id, or nil.
func callerUserID(ctx context.Context) *string {
	if u := caller(ctx).User(); u != nil {
		return &u.ID
	}
	return nil
}

// updateMedia renames, tags or files an asset. Published layouts showing
// it are pushed again (a zone shows its media live).
func (s *server) updateMedia(ctx context.Context, in *patchIn[MediaPatch]) (*bodyOut[MediaAsset], error) {
	var m *contentdb.MediaAsset
	err := s.contentTx(ctx, func(tx *store.Store, q *contentdb.Queries) error {
		cur, err := q.LockMedia(ctx, contentdb.LockMediaParams{OrgID: orgID(ctx), ID: in.ID})
		if err != nil {
			return found(err, "The media asset")
		}
		if err := in.check(cur.Version); err != nil {
			return err
		}
		p := contentdb.UpdateMediaParams{OrgID: orgID(ctx), ID: in.ID, Name: cur.Name, Tags: cur.Tags, FolderID: cur.FolderID}
		if in.Body.Name != nil {
			p.Name = strings.TrimSpace(*in.Body.Name)
		}
		if in.Body.Tags != nil {
			p.Tags = *in.Body.Tags
			if p.Tags == nil {
				p.Tags = []string{}
			}
		}
		if in.Body.FolderID.Set {
			p.FolderID = nil
			if !in.Body.FolderID.Null {
				p.FolderID = optID(in.Body.FolderID.Value)
			}
		}
		if m, err = q.UpdateMedia(ctx, p); err != nil {
			return err
		}
		return s.auditIn(ctx, tx, orgID(ctx), "media.updated", "media", m.ID, map[string]any{"name": m.Name})
	})
	if err != nil {
		return nil, err
	}
	s.push.PushOrg(ctx, orgID(ctx)) // playlists and layouts may show it
	_, rends, err := s.loadMedia(ctx, m.ID)
	if err != nil {
		return nil, err
	}
	return withETag(s.mediaOut(ctx, m, rends), m.Version), nil
}

// deleteMedia removes an asset no playlist or layout shows — in its working
// copy, or published.
func (s *server) deleteMedia(ctx context.Context, in *idMatchInput) (*struct{}, error) {
	var uploads []*contentdb.MediaUpload
	err := s.contentTx(ctx, func(tx *store.Store, q *contentdb.Queries) error {
		cur, err := q.LockMedia(ctx, contentdb.LockMediaParams{OrgID: orgID(ctx), ID: in.ID})
		if err != nil {
			return found(err, "The media asset")
		}
		if err := in.check(cur.Version); err != nil {
			return err
		}
		if names, err := q.PublishedPlaylistsUsingMedia(ctx, contentdb.PublishedPlaylistsUsingMediaParams{OrgID: orgID(ctx), MediaID: in.ID}); err != nil {
			return err
		} else if len(names) > 0 {
			return inUse("The published playlist " + quoteList(names) + " shows it. Publish it without this first.")
		}
		if names, err := q.PublishedLayoutsUsingMedia(ctx, contentdb.PublishedLayoutsUsingMediaParams{OrgID: orgID(ctx), MediaID: in.ID}); err != nil {
			return err
		} else if len(names) > 0 {
			return inUse("The published layout " + quoteList(names) + " shows it. Publish it without this first.")
		}
		if uploads, err = q.UploadsForMedia(ctx, contentdb.UploadsForMediaParams{OrgID: orgID(ctx), MediaID: in.ID}); err != nil {
			return err
		}
		if err := gone("The media asset")(q.DeleteMedia(ctx, contentdb.DeleteMediaParams{OrgID: orgID(ctx), ID: in.ID})); err != nil {
			return err
		}
		return s.auditIn(ctx, tx, orgID(ctx), "media.deleted", "media", in.ID, map[string]any{"name": cur.Name})
	})
	if err != nil {
		return nil, err
	}
	// Its stored files go when nothing else names them (the media worker's
	// sweep); an upload still in progress goes now.
	for _, u := range uploads {
		s.abortUpload(ctx, u)
	}
	return nil, nil
}

// quoteList names up to three things: “A”, “B” and 2 more.
func quoteList(names []string) string {
	var b strings.Builder
	for i, n := range names {
		if i == 3 {
			b.WriteString(" and more")
			break
		}
		if i > 0 {
			b.WriteString(", ")
		}
		b.WriteString("“" + n + "”")
	}
	return b.String()
}
