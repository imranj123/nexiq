package storage_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/nexiq/signage/cloud/internal/storage"
	"github.com/nexiq/signage/cloud/internal/storage/storagetest"
)

func TestMultipartUploadThroughPresignedParts(t *testing.T) {
	s := storagetest.New(t)
	ctx := context.Background()
	key := "uploads/org_1/upl_1"
	id, err := s.CreateMultipart(ctx, key, "video/mp4")
	if err != nil {
		t.Fatal(err)
	}
	// Parts other than the last must be at least 5 MiB, as on S3.
	first := bytes.Repeat([]byte("a"), 5<<20)
	last := []byte("the end")
	var parts []storage.Part
	for i, body := range [][]byte{first, last} {
		n := int32(i + 1)
		url, err := s.PresignPart(ctx, key, id, n, int64(len(body)), time.Minute)
		if err != nil {
			t.Fatal(err)
		}
		etag := put(t, url, body)
		parts = append(parts, storage.Part{Number: n, ETag: etag})
	}
	listed, err := s.ListParts(ctx, key, id)
	if err != nil {
		t.Fatal(err)
	}
	if len(listed) != 2 || listed[0].Size != 5<<20 || listed[1].Size != int64(len(last)) {
		t.Fatalf("parts = %+v", listed)
	}
	if err := s.CompleteMultipart(ctx, key, id, parts); err != nil {
		t.Fatal(err)
	}
	o, err := s.Head(ctx, key)
	if err != nil {
		t.Fatal(err)
	}
	if o.Size != int64(len(first)+len(last)) {
		t.Fatalf("size = %d", o.Size)
	}
}

func TestObjectsCopyGetListDelete(t *testing.T) {
	s := storagetest.New(t)
	ctx := context.Background()
	body := "hello, screens"
	if err := s.Put(ctx, "uploads/o/x", strings.NewReader(body), int64(len(body)), "text/plain"); err != nil {
		t.Fatal(err)
	}
	if err := s.Copy(ctx, "uploads/o/x", "media/o/abc", "image/png"); err != nil {
		t.Fatal(err)
	}
	r, n, err := s.Get(ctx, "media/o/abc")
	if err != nil {
		t.Fatal(err)
	}
	got, _ := io.ReadAll(r)
	_ = r.Close()
	if string(got) != body || n != int64(len(body)) {
		t.Fatalf("got %q (%d)", got, n)
	}
	var keys []string
	if err := s.List(ctx, "media/o/", func(o storage.Object) error { keys = append(keys, o.Key); return nil }); err != nil {
		t.Fatal(err)
	}
	if len(keys) != 1 || keys[0] != "media/o/abc" {
		t.Fatalf("listed %v", keys)
	}
	if err := s.Delete(ctx, "media/o/abc", "uploads/o/x", "never/existed"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Head(ctx, "media/o/abc"); !errors.Is(err, storage.ErrNotFound) {
		t.Fatalf("head after delete: %v", err)
	}
	if _, _, err := s.Get(ctx, "media/o/abc"); !errors.Is(err, storage.ErrNotFound) {
		t.Fatalf("get after delete: %v", err)
	}
}

func TestPresignedGetsUseThePublicEndpoint(t *testing.T) {
	s, err := storage.New(storage.Config{
		Endpoint: "http://s3.internal:9000", PublicEndpoint: "https://content.nexiq-media.net",
		Bucket: "media", AccessKey: "k", SecretKey: "s", PathStyle: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	u, err := s.PresignGet(context.Background(), "media/o/abc", 10*time.Minute, `a "file".png`)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(u, "https://content.nexiq-media.net/media/media/o/abc?") {
		t.Fatalf("url = %s", u)
	}
	if !strings.Contains(u, "X-Amz-Expires=600") || !strings.Contains(u, "response-content-disposition=attachment") {
		t.Fatalf("url = %s", u)
	}
}

func TestOriginIsWhereBrowsersReachTheBucket(t *testing.T) {
	for _, tc := range []struct {
		cfg  storage.Config
		want string
	}{
		{storage.Config{Endpoint: "http://s3:9000", PublicEndpoint: "http://localhost:9000/", PathStyle: true}, "http://localhost:9000"},
		{storage.Config{PublicEndpoint: "https://content.nexiq-media.net"}, "https://media.content.nexiq-media.net"},
		{storage.Config{Region: "eu-west-1"}, "https://media.s3.eu-west-1.amazonaws.com"},
	} {
		tc.cfg.Bucket, tc.cfg.AccessKey, tc.cfg.SecretKey = "media", "k", "s"
		s, err := storage.New(tc.cfg)
		if err != nil {
			t.Fatal(err)
		}
		if got := s.Origin(); got != tc.want {
			t.Errorf("%+v: origin = %q, want %q", tc.cfg, got, tc.want)
		}
	}
}

func TestConfigNeedsBothKeysOrNeither(t *testing.T) {
	if _, err := storage.New(storage.Config{Bucket: "b", AccessKey: "k"}); err == nil {
		t.Fatal("accepted an access key without a secret")
	}
	if _, err := storage.New(storage.Config{}); err == nil {
		t.Fatal("accepted no bucket")
	}
}

func TestAbortingAnUploadTwiceIsFine(t *testing.T) {
	s := storagetest.New(t)
	ctx := context.Background()
	id, err := s.CreateMultipart(ctx, "uploads/o/u", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.AbortMultipart(ctx, "uploads/o/u", id); err != nil {
		t.Fatal(err)
	}
	if err := s.AbortMultipart(ctx, "uploads/o/u", id); err != nil {
		t.Fatalf("second abort: %v", err)
	}
}

func put(t *testing.T, url string, body []byte) string {
	t.Helper()
	req, _ := http.NewRequestWithContext(context.Background(), http.MethodPut, url, bytes.NewReader(body))
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(res.Body)
		t.Fatalf("PUT part: %d %s", res.StatusCode, b)
	}
	return res.Header.Get("ETag")
}
