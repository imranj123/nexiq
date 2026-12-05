package assets

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/nexiq/signage/protocol/devicewire"
)

func sum(s string) *string {
	h := sha256.Sum256([]byte(s))
	v := hex.EncodeToString(h[:])
	return &v
}

func stored(body string) devicewire.ManifestAsset {
	s := sum(body)
	return devicewire.ManifestAsset{Kind: "image", URL: "/v1/device/assets/" + *s, Size: int64(len(body)), SHA256: s}
}

// cloud serves stored files as the gateway does: with the token, a
// redirect to the content domain (another host), which serves them with
// Range.
type cloud struct {
	gateway, content *httptest.Server
	files            map[string]string // sha -> body
	mu               sync.Mutex
	gatewayAuth      []string // Authorization each gateway request had
	contentAuth      []string // and each content request
	ranges           []string
	cut              int // bytes after which the content domain drops the connection once
}

func newCloud(t *testing.T, bodies ...string) *cloud {
	t.Helper()
	c := &cloud{files: map[string]string{}}
	for _, b := range bodies {
		c.files[*sum(b)] = b
	}
	c.content = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c.mu.Lock()
		c.contentAuth = append(c.contentAuth, r.Header.Get("Authorization"))
		c.ranges = append(c.ranges, r.Header.Get("Range"))
		cut := c.cut
		c.cut = 0
		c.mu.Unlock()
		body, ok := c.files[strings.TrimPrefix(r.URL.Path, "/")]
		if !ok {
			http.NotFound(w, r)
			return
		}
		if cut > 0 {
			w.Header().Set("Content-Length", strconv.Itoa(len(body)))
			_, _ = w.Write([]byte(body[:cut]))
			panic(http.ErrAbortHandler) // the link drops mid-file
		}
		http.ServeContent(w, r, "", time.Time{}, strings.NewReader(body))
	}))
	t.Cleanup(c.content.Close)
	c.gateway = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c.mu.Lock()
		c.gatewayAuth = append(c.gatewayAuth, r.Header.Get("Authorization"))
		c.mu.Unlock()
		if r.Header.Get("Authorization") != "Bearer tok" {
			http.Error(w, "no", http.StatusUnauthorized)
			return
		}
		http.Redirect(w, r, c.content.URL+"/"+strings.TrimPrefix(r.URL.Path, "/v1/device/assets/"), http.StatusFound)
	}))
	t.Cleanup(c.gateway.Close)
	return c
}

func (c *cloud) source() Source { return Source{Base: c.gateway.URL, Token: "tok"} }

// Stored files come from the cloud with the device's token, which never
// reaches the content domain, and are kept by checksum.
func TestStoredAssetsComeThroughTheCloudWithTheTokenOnlyThere(t *testing.T) {
	cl := newCloud(t, "image-a")
	c, err := New(t.TempDir(), cl.gateway.Client(), 0)
	if err != nil {
		t.Fatal(err)
	}
	a := stored("image-a")
	missing, errs := c.Sync(context.Background(), map[string]devicewire.ManifestAsset{"med_a": a}, cl.source())
	if len(missing) != 0 {
		t.Fatalf("missing %v: %v", missing, errs)
	}
	p, ok := c.Path(a)
	if b, _ := os.ReadFile(p); !ok || string(b) != "image-a" || filepath.Base(p) != *a.SHA256 {
		t.Fatalf("cached %s %v %q", p, ok, b)
	}
	if cl.gatewayAuth[0] != "Bearer tok" || cl.contentAuth[0] != "" {
		t.Fatalf("token: to the cloud %q, to the content domain %q", cl.gatewayAuth, cl.contentAuth)
	}
	// An absolute URL elsewhere (from before P8) gets no token either.
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			t.Errorf("sent the token to %s", r.Host)
		}
		_, _ = w.Write([]byte("legacy"))
	}))
	defer other.Close()
	legacy := devicewire.ManifestAsset{Kind: "image", URL: other.URL + "/x.png"}
	if missing, errs := c.Sync(context.Background(), map[string]devicewire.ManifestAsset{"old": legacy}, cl.source()); len(missing) != 0 {
		t.Fatal(errs)
	}
	if p, ok := c.Path(legacy); !ok || !strings.HasPrefix(filepath.Base(p), "u-") {
		t.Fatalf("legacy asset: %s %v", p, ok)
	}
}

func TestADownloadIsKeptOnlyIfItMatchesItsChecksum(t *testing.T) {
	cl := newCloud(t, "tampered")
	c, _ := New(t.TempDir(), cl.gateway.Client(), 0)
	a := stored("image-b")
	cl.files[*a.SHA256] = "tampered" // the store answers the wrong bytes
	missing, errs := c.Sync(context.Background(), map[string]devicewire.ManifestAsset{"med_b": a}, cl.source())
	if len(missing) != 1 || !errors.Is(errs["med_b"], ErrChecksum) {
		t.Fatalf("missing %v errs %v", missing, errs)
	}
	if _, ok := c.Path(a); ok {
		t.Fatal("kept a file with the wrong checksum")
	}
	entries, _ := os.ReadDir(c.dir)
	if len(entries) != 0 {
		t.Fatalf("left %v behind", entries)
	}
}

// A download cut off midway continues where it stopped, with Range.
func TestAnInterruptedDownloadResumes(t *testing.T) {
	body := strings.Repeat("0123456789", 5000)
	cl := newCloud(t, body)
	cl.cut = 20000
	c, _ := New(t.TempDir(), cl.gateway.Client(), 0)
	a := stored(body)
	want := map[string]devicewire.ManifestAsset{"med": a}
	if missing, _ := c.Sync(context.Background(), want, cl.source()); len(missing) != 1 {
		t.Fatal("a cut download counted as done")
	}
	part, err := os.Stat(filepath.Join(c.dir, *a.SHA256+".part"))
	if err != nil || part.Size() != 20000 {
		t.Fatalf("partial file: %v %v", part, err)
	}
	if missing, errs := c.Sync(context.Background(), want, cl.source()); len(missing) != 0 {
		t.Fatal(errs)
	}
	if got := cl.ranges[len(cl.ranges)-1]; got != "bytes=20000-" {
		t.Fatalf("second request asked for %q", got)
	}
	p, ok := c.Path(a)
	if b, _ := os.ReadFile(p); !ok || string(b) != body {
		t.Fatal("the resumed file is not the whole file")
	}
}

// A partial file that turns out wrong is dropped, and the next attempt
// starts over.
func TestACorruptPartialDownloadStartsOver(t *testing.T) {
	body := strings.Repeat("abcdef", 1000)
	cl := newCloud(t, body)
	c, _ := New(t.TempDir(), cl.gateway.Client(), 0)
	a := stored(body)
	if err := os.WriteFile(filepath.Join(c.dir, *a.SHA256+".part"), []byte("garbage!"), 0o600); err != nil {
		t.Fatal(err)
	}
	want := map[string]devicewire.ManifestAsset{"med": a}
	if missing, errs := c.Sync(context.Background(), want, cl.source()); len(missing) != 1 || !errors.Is(errs["med"], ErrChecksum) {
		t.Fatalf("a corrupt resume: %v %v", missing, errs)
	}
	if missing, errs := c.Sync(context.Background(), want, cl.source()); len(missing) != 0 {
		t.Fatalf("starting over: %v", errs)
	}
}

// What the manifest no longer names stays, most recently used first, within
// the budget; what it names is never evicted.
func TestUnpinnedFilesAreEvictedLeastRecentlyUsedFirst(t *testing.T) {
	bodies := []string{strings.Repeat("a", 100), strings.Repeat("b", 100), strings.Repeat("c", 100), strings.Repeat("d", 100)}
	cl := newCloud(t, bodies...)
	c, _ := New(t.TempDir(), cl.gateway.Client(), 150) // room for one unpinned file
	ctx := context.Background()
	assets := make([]devicewire.ManifestAsset, len(bodies))
	for i, b := range bodies {
		assets[i] = stored(b)
	}
	sync := func(ids ...int) {
		t.Helper()
		want := map[string]devicewire.ManifestAsset{}
		for _, i := range ids {
			want[fmt.Sprint(i)] = assets[i]
		}
		if missing, errs := c.Sync(ctx, want, cl.source()); len(missing) != 0 {
			t.Fatal(errs)
		}
	}
	cached := func(i int) bool { _, ok := c.Path(assets[i]); return ok }
	sync(0, 1, 2) // all pinned, over budget: nothing goes
	if !cached(0) || !cached(1) || !cached(2) {
		t.Fatal("evicted a pinned file")
	}
	// 0 and 1 were used at the same moment; make 0 the older.
	old := time.Now().Add(-time.Hour)
	_ = os.Chtimes(filepath.Join(c.dir, *assets[0].SHA256), old, old)
	sync(2, 3) // 0 and 1 unpinned; one fits: 1 (newer) stays
	if cached(0) || !cached(1) || !cached(2) || !cached(3) {
		t.Fatalf("after unpinning: 0=%v 1=%v 2=%v 3=%v", cached(0), cached(1), cached(2), cached(3))
	}
	// Back to 1: no download.
	n := len(cl.gatewayAuth)
	sync(1)
	if len(cl.gatewayAuth) != n {
		t.Fatal("downloaded a file it still had")
	}
}

func TestOnlyTheCloudAndOldWebAddressesAreFetched(t *testing.T) {
	c, _ := New(t.TempDir(), nil, 0)
	bad := "not-a-checksum"
	want := map[string]devicewire.ManifestAsset{
		"file":      {Kind: "image", URL: "file:///etc/passwd"},
		"scheme":    {Kind: "image", URL: "ftp://example.com/a"},
		"traversal": {Kind: "image", URL: "/v1/device/assets/x", SHA256: &bad},
		"no-base":   stored("x"),
		"data":      {Kind: "image", URL: "data:text/plain;base64,aGVsbG8="},
	}
	missing, errs := c.Sync(context.Background(), want, Source{})
	if len(missing) != 4 || errs["data"] != nil {
		t.Fatalf("missing %v errs %v", missing, errs)
	}
	if p, ok := c.Path(want["data"]); !ok {
		t.Fatal("data: URL not cached")
	} else if b, _ := os.ReadFile(p); string(b) != "hello" {
		t.Fatalf("data: URL body %q", b)
	}
}

// At start, anything in the directory that is not the cache's own goes.
func TestStrayFilesAreRemovedAtStart(t *testing.T) {
	dir := t.TempDir()
	good := *sum("x")
	for name, body := range map[string]string{
		good: "x", good + ".part": "x", "u-0123456789abcdef0123456789abcdef": "y",
		"../escape": "", "notes.txt": "hi", strings.Repeat("a", 64): "", // empty: a crash left it
	} {
		_ = os.WriteFile(filepath.Join(dir, filepath.Base(name)), []byte(body), 0o600)
	}
	if err := os.Mkdir(filepath.Join(dir, "sub"), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := New(dir, nil, 0); err != nil {
		t.Fatal(err)
	}
	entries, _ := os.ReadDir(dir)
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	if len(names) != 3 {
		t.Fatalf("left %v", names)
	}
}

func TestClear(t *testing.T) {
	c, _ := New(t.TempDir(), nil, 0)
	if _, errs := c.Sync(context.Background(), map[string]devicewire.ManifestAsset{"d": {URL: "data:,x"}}, Source{}); len(errs) != 0 {
		t.Fatal(errs)
	}
	if err := c.Clear(); err != nil {
		t.Fatal(err)
	}
	if entries, _ := os.ReadDir(c.dir); len(entries) != 0 {
		t.Fatalf("left %v", entries)
	}
}

func TestOnlyCompletedMediaIsSharedWithTheContentGroup(t *testing.T) {
	dir := t.TempDir()
	key := strings.Repeat("a", 64)
	complete, partial, secret := filepath.Join(dir, key), filepath.Join(dir, key+".part"), filepath.Join(t.TempDir(), "identity.json")
	for _, path := range []string{complete, partial, secret} {
		if err := os.WriteFile(path, []byte("media"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := New(dir, nil, 0); err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]os.FileMode{complete: 0o640, partial: 0o600, secret: 0o600} {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != want {
			t.Errorf("%s permissions %o, want %o", path, info.Mode().Perm(), want)
		}
	}
	cache, err := New(t.TempDir(), nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	asset := devicewire.ManifestAsset{Kind: "image", URL: "data:text/plain;base64,bWVkaWE=", SHA256: sum("media"), Size: 5}
	missing, failures := cache.Sync(context.Background(), map[string]devicewire.ManifestAsset{"a": asset}, Source{})
	if len(missing) > 0 || len(failures) > 0 {
		t.Fatalf("download: %v %v", missing, failures)
	}
	path, ok := cache.Path(asset)
	if !ok {
		t.Fatal("missing downloaded media")
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o640 {
		t.Fatalf("downloaded permissions %o", info.Mode().Perm())
	}
}
