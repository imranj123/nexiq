package api

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/nexiq/signage/cloud/internal/store"
	"github.com/nexiq/signage/cloud/internal/store/contentdb"
)

// Content: the organization's playlists, media, layouts, widgets, schedules,
// groups, approvals, walls and mesh servers, in typed tables
// (internal/store/contentdb). Every handler runs its queries in one
// transaction that can see only the caller's organization (s.content).
// References between rows are composite foreign keys, so the database
// refuses a reference into another tenant or to something that is gone:
// on a write that is invalid_reference, on a delete in_use.

// Refusals specific to content.
var (
	errTemplateReadOnly = problem(http.StatusForbidden, CodeTemplateReadOnly,
		"Templates are read-only; duplicate one to edit it.")
	errAlreadyDecided = problem(http.StatusConflict, CodeAlreadyDecided, "This approval was already decided.")
	errSelfApproval   = problem(http.StatusForbidden, CodeSelfApproval, "You cannot approve your own submission.")
	errAlreadyPending = problem(http.StatusConflict, CodeAlreadyPending,
		"It is already waiting for approval; decide or withdraw that request first.")
	errChangedSinceRequest = problem(http.StatusConflict, CodeChangedSinceRequest,
		"It changed after it was sent for approval, so this request no longer describes it. Ask again.")
)

// content runs fn with the typed queries in a transaction that sees only
// the caller's organization, and turns database refusals into problems.
func (s *server) content(ctx context.Context, fn func(q *contentdb.Queries) error) error {
	return writeError(s.store.Content(ctx, orgID(ctx), fn))
}

// contentTx is content with the transaction's store too, for audit entries
// written with the change.
func (s *server) contentTx(ctx context.Context, fn func(tx *store.Store, q *contentdb.Queries) error) error {
	return writeError(s.store.ContentTx(ctx, orgID(ctx), fn))
}

// writeError maps what the database refuses on a write.
func writeError(err error) error {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		return err
	}
	switch pgErr.Code {
	case "23503": // foreign_key_violation: a reference to nothing in this organization
		return problem(http.StatusBadRequest, CodeInvalidReference,
			"A referenced "+referencedNoun(pgErr.ConstraintName)+" does not exist in this organization.")
	case "23514", "22P02", "22003": // check_violation, invalid text, out of range
		return problem(http.StatusBadRequest, CodeBadRequest, "A value is out of range.")
	}
	return err
}

// deleteError maps what the database refuses on a delete: something still
// uses the row.
func deleteError(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23503" {
		return inUse(usedBy(pgErr.ConstraintName) + " Remove it from there first.")
	}
	return err
}

func inUse(msg string) error { return problem(http.StatusConflict, CodeInUse, msg) }

// referencedNoun names what a foreign key points at, from its name.
func referencedNoun(constraint string) string {
	for _, m := range []struct{ part, noun string }{
		{"asset_id", "media asset"},
		{"media_id", "media asset"},
		{"folder_id", "folder"},
		{"playlist", "playlist"},
		{"layout", "layout"},
		{"widget", "widget"},
		{"product", "product"},
		{"device_id", "screen"},
		{"group", "group"},
		{"workspace", "workspace"},
		{"schedule", "schedule"},
		{"wall", "wall"},
	} {
		if strings.Contains(constraint, m.part) {
			return m.noun
		}
	}
	return "item"
}

// usedBy says what holds on to a row a delete could not remove.
func usedBy(constraint string) string {
	switch {
	case strings.HasPrefix(constraint, "devices_"):
		return "Screens are showing it."
	case strings.HasPrefix(constraint, "playlist_items_"):
		return "A playlist shows it."
	case strings.HasPrefix(constraint, "layout_zones_"):
		return "A layout shows it."
	case strings.HasPrefix(constraint, "menu_items_"):
		return "A menu includes it."
	case strings.HasPrefix(constraint, "schedules_"):
		return "A schedule plays it."
	}
	return "Something still uses it."
}

// ── Versions ─────────────────────────────────────────────────────────

// etag is a resource's entity tag: its version, quoted.
func etag(version int64) string { return `"` + strconv.FormatInt(version, 10) + `"` }

// IfMatch is the precondition a change may carry: the version it was based
// on. Without it the change applies to whatever is current.
type IfMatch struct {
	IfMatch string `header:"If-Match" maxLength:"200" doc:"The version (ETag) the change is based on. If the resource has changed since, the request fails with 412 version_conflict instead of overwriting the other change."`
}

// check fails with 412 when the precondition names another version.
func (m IfMatch) check(current int64) error {
	h := strings.TrimSpace(m.IfMatch)
	if h == "" || h == "*" {
		return nil
	}
	for _, tag := range strings.Split(h, ",") {
		tag = strings.TrimPrefix(strings.TrimSpace(tag), "W/")
		if strings.Trim(tag, `"`) == strconv.FormatInt(current, 10) {
			return nil
		}
	}
	return problem(http.StatusPreconditionFailed, CodeVersionConflict,
		"Someone else changed it since you loaded it. Reload to see their change, then make yours again.")
}

// ── Paging and rows ──────────────────────────────────────────────────

// timeCursor is a (updated_at, id) keyset position as the queries take it.
func timeCursor(pp PageParams) (at *time.Time, id *string, limit int, err error) {
	after, err := pp.after()
	if err != nil || after == nil {
		return nil, nil, pp.limit(), err
	}
	ts, perr := time.Parse(time.RFC3339Nano, after.Key)
	if perr != nil {
		return nil, nil, 0, badCursor()
	}
	return &ts, &after.ID, pp.limit(), nil
}

// pageRows trims a limit+1 result to limit and derives the next cursor.
func pageRows[R any](rows []R, limit int, key func(R) (time.Time, string)) ([]R, *store.Cursor) {
	if len(rows) <= limit {
		return rows, nil
	}
	rows = rows[:limit]
	at, id := key(rows[limit-1])
	return rows, &store.Cursor{Key: at.UTC().Format(time.RFC3339Nano), ID: id}
}

func rfc3339(t time.Time) string { return t.UTC().Format(time.RFC3339) }

func optTime(t *time.Time) string {
	if t == nil {
		return ""
	}
	return rfc3339(*t)
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// optID is a nullable id column from a request's value ("" is none).
func optID(id string) *string {
	if id == "" {
		return nil
	}
	return &id
}

// found turns "no row" into the kind's 404.
func found(err error, noun string) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return notFound(noun)
	}
	return err
}

// gone checks a delete: what still uses the row is in_use, a delete that
// matched nothing the kind's 404. gone("The folder")(q.DeleteFolder(…)).
func gone(noun string) func(n int64, err error) error {
	return func(n int64, err error) error {
		if err != nil {
			return deleteError(err)
		}
		if n == 0 {
			return notFound(noun)
		}
		return nil
	}
}

// bodyOut is a single resource, with its version as the ETag.
type bodyOut[T any] struct {
	ETag string `header:"ETag"`
	Body T
}

func withETag[T any](v T, version int64) *bodyOut[T] {
	return &bodyOut[T]{ETag: etag(version), Body: v}
}

type idInput struct {
	ID string `path:"id" maxLength:"128"`
}

type idMatchInput struct {
	ID string `path:"id" maxLength:"128"`
	IfMatch
}

type createIn[C any] struct{ Body C }

type patchIn[P any] struct {
	ID string `path:"id" maxLength:"128"`
	IfMatch
	Body P
}
