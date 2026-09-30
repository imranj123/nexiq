package api

import (
	"encoding/base64"
	"encoding/json"
	"net/http"

	"github.com/nexiq/signage/cloud/internal/store"
)

// PageParams are the query parameters of every collection.
type PageParams struct {
	Limit  int    `query:"limit" minimum:"1" maximum:"500" default:"100" doc:"How many items to return."`
	Cursor string `query:"cursor" maxLength:"512" doc:"Continue after the previous page: its next_cursor."`
}

// Page is one page of a collection.
type Page[T any] struct {
	Items      []T    `json:"items" doc:"The items on this page."`
	NextCursor string `json:"next_cursor,omitempty" doc:"Pass as cursor to get the next page; absent on the last page."`
}

// after decodes the cursor parameter.
func (p PageParams) after() (*store.Cursor, error) {
	if p.Cursor == "" {
		return nil, nil
	}
	raw, err := base64.RawURLEncoding.DecodeString(p.Cursor)
	if err != nil {
		return nil, badCursor()
	}
	var c store.Cursor
	if err := json.Unmarshal(raw, &c); err != nil || c.ID == "" {
		return nil, badCursor()
	}
	return &c, nil
}

func (p PageParams) limit() int {
	if p.Limit <= 0 {
		return 100
	}
	return p.Limit
}

func badCursor() error {
	return problem(http.StatusBadRequest, CodeInvalidCursor, "The cursor is not valid for this listing; start again without one.")
}

func encodeCursor(c *store.Cursor) string {
	if c == nil {
		return ""
	}
	b, _ := json.Marshal(c)
	return base64.RawURLEncoding.EncodeToString(b)
}

// PageOutput wraps a page as a Huma response.
type PageOutput[T any] struct {
	Body Page[T]
}

func pageOf[T any](items []T, next *store.Cursor) *PageOutput[T] {
	if items == nil {
		items = []T{}
	}
	return &PageOutput[T]{Body: Page[T]{Items: items, NextCursor: encodeCursor(next)}}
}
