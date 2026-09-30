// Package storagetest runs an in-memory S3 (gofakes3) for tests.
package storagetest

import (
	"context"
	"net/http/httptest"
	"testing"

	"github.com/johannesboyne/gofakes3"
	"github.com/johannesboyne/gofakes3/backend/s3mem"

	"github.com/nexiq/signage/cloud/internal/storage"
)

// New starts a fake S3 with an empty bucket and returns a Store on it. The
// public endpoint is the same server.
func New(t testing.TB) *storage.Store {
	t.Helper()
	srv := httptest.NewServer(gofakes3.New(s3mem.New(), gofakes3.WithAutoBucket(true)).Server())
	t.Cleanup(srv.Close)
	s, err := storage.New(storage.Config{
		Endpoint: srv.URL, Bucket: "nexiq-test", AccessKey: "test", SecretKey: "test", PathStyle: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.EnsureBucket(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	return s
}
