// Package assets keeps the media a manifest names on the data partition, so
// the screen plays without a network.
//
// Files are named by content: a stored asset by its SHA-256 (the cloud names
// every one that way since P8), and one from before P8 by a hash of its URL.
// No manifest can make the cache write outside its directory, and a
// download is kept only once it matches its checksum.
//
// Downloads resume: a partial file (<name>.part) survives a restart or a
// dropped link and continues with a Range request. Everything the current
// manifest names is pinned; files it no longer names stay, most recently
// used first, within a byte budget, so switching back to earlier content
// needs no download.
package assets

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/nexiq/signage/protocol/devicewire"
)

// MaxBytes caps a single asset so a bad URL cannot fill the disk.
const MaxBytes int64 = 4 << 30

// ErrChecksum: a download did not match the checksum in the manifest.
var ErrChecksum = errors.New("assets: checksum mismatch")

var (
	shaName    = regexp.MustCompile(`^[0-9a-f]{64}$`)
	legacyName = regexp.MustCompile(`^u-[0-9a-f]{32}$`)
)

// Source is where relative asset URLs are fetched: the cloud the device is
// connected to, with its access token. The token goes to that origin only.
type Source struct {
	Base  string // https://devices.example (no path)
	Token string
}

// Cache is a directory of downloaded assets. It is safe for concurrent use.
type Cache struct {
	dir    string
	client *http.Client
	budget int64 // bytes the unpinned files may take; <= 0: no limit
	mu     sync.Mutex
}

// New opens the cache in dir, keeping unpinned files within budget bytes
// (0: unlimited). Files that are not the cache's own are removed.
func New(dir string, client *http.Client, budget int64) (*Cache, error) {
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return nil, err
	}
	if client == nil {
		client = http.DefaultClient
	}
	// The device's token goes to the cloud's own origin only: a redirect
	// anywhere else (the download link on the content domain) loses it,
	// whatever Go's default would forward.
	own := *client
	own.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) >= 5 {
			return errors.New("assets: too many redirects")
		}
		if req.URL.Scheme != "https" && req.URL.Scheme != "http" {
			return fmt.Errorf("assets: redirect to %s", req.URL.Scheme)
		}
		if req.URL.Scheme != via[0].URL.Scheme || req.URL.Host != via[0].URL.Host {
			req.Header.Del("Authorization")
		}
		return nil
	}
	c := &Cache{dir: dir, client: &own, budget: budget}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		name := strings.TrimSuffix(e.Name(), ".part")
		info, err := e.Info()
		if !e.Type().IsRegular() || err != nil || info.Size() == 0 ||
			(!shaName.MatchString(name) && !legacyName.MatchString(name)) {
			_ = os.RemoveAll(filepath.Join(dir, e.Name()))
			continue
		}
		// Only completed cache entries are shared with the read-only content
		// group. Partial downloads and all other daemon state remain private.
		if !strings.HasSuffix(e.Name(), ".part") {
			if err := os.Chmod(filepath.Join(dir, e.Name()), 0o640); err != nil { //nolint:gosec // G302: completed public media is intentionally read-only to the content group.
				return nil, err
			}
		}
	}
	return c, nil
}

// Key names an asset's file: its checksum, or for an asset from before P8
// (no checksum) a hash of its URL. "" means the manifest's checksum is not
// one.
func Key(a devicewire.ManifestAsset) string {
	if a.SHA256 != nil {
		s := strings.ToLower(strings.TrimPrefix(*a.SHA256, "sha256:"))
		if !shaName.MatchString(s) {
			return ""
		}
		return s
	}
	h := sha256.Sum256([]byte(a.URL))
	return "u-" + hex.EncodeToString(h[:16])
}

// Path is where a is cached, and whether it is there.
func (c *Cache) Path(a devicewire.ManifestAsset) (string, bool) {
	k := Key(a)
	if k == "" {
		return "", false
	}
	p := filepath.Join(c.dir, k)
	fi, err := os.Stat(p)
	if err != nil || !fi.Mode().IsRegular() || (a.Size > 0 && a.SHA256 != nil && fi.Size() != a.Size) {
		return p, false
	}
	return p, true
}

// Sync downloads every asset in want that is not cached, then trims what
// want does not name to the budget. It returns the ids it could not fetch,
// and the first error for each.
func (c *Cache) Sync(ctx context.Context, want map[string]devicewire.ManifestAsset, src Source) (missing []string, errs map[string]error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	pinned := map[string]bool{}
	errs = map[string]error{}
	ids := make([]string, 0, len(want))
	for id := range want {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	now := time.Now()
	for _, id := range ids {
		a := want[id]
		k := Key(a)
		if k == "" {
			missing, errs[id] = append(missing, id), errors.New("assets: not a SHA-256 checksum")
			continue
		}
		pinned[k] = true
		if p, ok := c.Path(a); ok {
			_ = os.Chtimes(p, now, now) // recently used
			continue
		}
		if err := c.fetch(ctx, a, k, src); err != nil {
			missing = append(missing, id)
			errs[id] = err
		}
	}
	if err := c.trim(pinned); err != nil {
		errs[""] = err // not an asset: a file that would not go
	}
	return missing, errs
}

// Clear removes every cached file.
func (c *Cache) Clear() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	entries, err := os.ReadDir(c.dir)
	if err != nil {
		return err
	}
	var errs []error
	for _, e := range entries {
		errs = append(errs, os.RemoveAll(filepath.Join(c.dir, e.Name())))
	}
	return errors.Join(errs...)
}

// trim removes unpinned files, least recently used first, until they fit
// the budget. Partial downloads nothing wants any more go too.
func (c *Cache) trim(pinned map[string]bool) error {
	entries, err := os.ReadDir(c.dir)
	if err != nil {
		return err
	}
	type file struct {
		name string
		size int64
		used time.Time
	}
	var loose []file
	var total int64
	var errs []error
	for _, e := range entries {
		name := e.Name()
		if base, ok := strings.CutSuffix(name, ".part"); ok {
			if !pinned[base] {
				errs = append(errs, os.Remove(filepath.Join(c.dir, name)))
			}
			continue
		}
		if pinned[name] {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		loose = append(loose, file{name, info.Size(), info.ModTime()})
		total += info.Size()
	}
	if c.budget <= 0 {
		return errors.Join(errs...)
	}
	sort.Slice(loose, func(i, j int) bool { return loose[i].used.Before(loose[j].used) })
	for _, f := range loose {
		if total <= c.budget {
			break
		}
		if err := os.Remove(filepath.Join(c.dir, f.name)); err != nil {
			errs = append(errs, err)
			continue
		}
		total -= f.size
	}
	return errors.Join(errs...)
}

// fetch downloads a into its file, resuming a partial download.
func (c *Cache) fetch(ctx context.Context, a devicewire.ManifestAsset, key string, src Source) error {
	if a.Size > MaxBytes {
		return fmt.Errorf("assets: larger than %d bytes", MaxBytes)
	}
	part := filepath.Join(c.dir, key+".part")
	f, err := os.OpenFile(part, os.O_RDWR|os.O_CREATE, 0o600) //nolint:gosec // G304: a name we made from a checksum
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	h := sha256.New()
	have, err := io.Copy(h, f) // what an earlier attempt got
	if err != nil {
		return err
	}
	if a.SHA256 == nil { // no checksum to resume against: start over
		if err := f.Truncate(0); err != nil {
			return err
		}
		have, h = 0, sha256.New()
	}
	body, fromStart, err := c.open(ctx, a.URL, src, have)
	if err != nil {
		return err
	}
	defer func() { _ = body.Close() }()
	if fromStart && have > 0 {
		if err := f.Truncate(0); err != nil {
			return err
		}
		have, h = 0, sha256.New()
	}
	if _, err := f.Seek(have, io.SeekStart); err != nil {
		return err
	}
	n, err := io.Copy(io.MultiWriter(f, h), io.LimitReader(body, MaxBytes-have+1))
	if err == nil && have+n > MaxBytes {
		err = fmt.Errorf("assets: larger than %d bytes", MaxBytes)
	}
	if err == nil {
		err = f.Sync()
	}
	if err != nil {
		return err // the part stays, for the next attempt to resume
	}
	if a.SHA256 != nil && hex.EncodeToString(h.Sum(nil)) != key {
		_ = os.Remove(part)
		return ErrChecksum
	}
	if err := f.Chmod(0o640); err != nil {
		return err
	}
	if err := f.Sync(); err != nil {
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(part, filepath.Join(c.dir, key))
}

// open reads an asset from offset: a URL relative to the cloud (with its
// token), an http(s) URL (from before P8), or a data: URL. Nothing else is
// fetched: a manifest can't point the daemon at local files. fromStart says
// the body begins at 0 regardless (no Range support).
func (c *Cache) open(ctx context.Context, raw string, src Source, offset int64) (body io.ReadCloser, fromStart bool, err error) {
	if rest, ok := strings.CutPrefix(raw, "data:"); ok {
		r, err := dataURL(rest)
		return r, true, err
	}
	target, err := url.Parse(raw)
	if err != nil {
		return nil, false, fmt.Errorf("assets: cannot fetch %q", raw)
	}
	var base *url.URL
	if src.Base != "" {
		if base, err = url.Parse(src.Base); err != nil {
			return nil, false, err
		}
	}
	cloud := false
	if !target.IsAbs() {
		if base == nil || !strings.HasPrefix(target.Path, "/") || target.Host != "" {
			return nil, false, fmt.Errorf("assets: cannot fetch %q", raw)
		}
		target, cloud = base.ResolveReference(target), true
	} else if base != nil && target.Scheme == base.Scheme && target.Host == base.Host {
		cloud = true
	}
	if (target.Scheme != "https" && target.Scheme != "http") || target.Host == "" {
		return nil, false, fmt.Errorf("assets: cannot fetch %q", raw)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target.String(), nil)
	if err != nil {
		return nil, false, err
	}
	if cloud && src.Token != "" {
		// Only here: CheckRedirect (New) drops it on leaving this origin.
		req.Header.Set("Authorization", "Bearer "+src.Token)
	}
	if offset > 0 {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-", offset))
	}
	resp, err := c.client.Do(req)
	if err != nil {
		return nil, false, err
	}
	switch {
	case resp.StatusCode == http.StatusPartialContent && offset > 0:
		return resp.Body, false, nil
	case resp.StatusCode == http.StatusOK:
		return resp.Body, true, nil
	case resp.StatusCode == http.StatusRequestedRangeNotSatisfiable:
		// The part is whole (or wrong): the checksum decides.
		_ = resp.Body.Close()
		return io.NopCloser(strings.NewReader("")), false, nil
	default:
		_ = resp.Body.Close()
		return nil, false, fmt.Errorf("assets: HTTP %d", resp.StatusCode)
	}
}

func dataURL(rest string) (io.ReadCloser, error) {
	meta, data, ok := strings.Cut(rest, ",")
	if !ok {
		return nil, errors.New("assets: a data URL without data")
	}
	if strings.HasSuffix(meta, ";base64") {
		b, err := base64.StdEncoding.DecodeString(data)
		if err != nil {
			return nil, fmt.Errorf("assets: data URL: %w", err)
		}
		return io.NopCloser(strings.NewReader(string(b))), nil
	}
	s, err := url.PathUnescape(data)
	if err != nil {
		return nil, err
	}
	return io.NopCloser(strings.NewReader(s)), nil
}

// usage is what the cache's files take now.
func usage(dir string) int64 {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0
	}
	var n int64
	for _, e := range entries {
		if info, err := e.Info(); err == nil && info.Mode().IsRegular() {
			n += info.Size()
		}
	}
	return n
}
