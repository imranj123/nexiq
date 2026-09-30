package ota

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"

	"github.com/nexiq/signage/protocol/devicewire"
)

var (
	errNoSpace = errors.New("ota: not enough free space for the bundle")
	errGone    = errors.New("ota: the offer is gone")
)

// spare is kept free beyond the bundle, for everything else on /data.
const spare = 64 << 20

// fetch downloads a bundle to dst, resuming a partial download in
// dst.part: the cloud answers with a redirect to storage, which honours
// Range. The bearer token goes only to the cloud; Go drops it when a
// redirect leaves the host. The size is checked here, the checksum by
// verify.
func fetch(ctx context.Context, client *http.Client, url, token, dst string, want devicewire.Bundle, progress func(int64)) error {
	if st, err := os.Stat(dst); err == nil && st.Size() == want.Size {
		return nil
	}
	part := dst + ".part"
	have := int64(0)
	if st, err := os.Stat(part); err == nil {
		have = st.Size()
		if have > want.Size {
			_ = os.Remove(part)
			have = 0
		}
	}
	if free := freeBytes(dst); free >= 0 && free < want.Size-have+spare {
		return errNoSpace
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if have > 0 {
		req.Header.Set("Range", "bytes="+strconv.FormatInt(have, 10)+"-")
	}
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = res.Body.Close() }()
	flags := os.O_CREATE | os.O_WRONLY
	switch res.StatusCode {
	case http.StatusPartialContent:
		flags |= os.O_APPEND
	case http.StatusOK:
		flags |= os.O_TRUNC
		have = 0
	case http.StatusRequestedRangeNotSatisfiable:
		if have == want.Size {
			return os.Rename(part, dst)
		}
		_ = os.Remove(part)
		return fmt.Errorf("ota: storage refused the range; starting over")
	case http.StatusGone, http.StatusNotFound:
		return errGone
	default:
		return fmt.Errorf("ota: bundle download: %s", res.Status)
	}
	f, err := os.OpenFile(part, flags, 0o600) //nolint:gosec // G304: a name built from the offer's checksum
	if err != nil {
		return err
	}
	w := &counting{w: f, n: have, report: progress}
	_, copyErr := io.Copy(w, io.LimitReader(res.Body, want.Size-have+1))
	closeErr := f.Close()
	if copyErr != nil {
		return copyErr
	}
	if closeErr != nil {
		return closeErr
	}
	switch {
	case w.n > want.Size:
		_ = os.Remove(part)
		return fmt.Errorf("ota: the bundle is larger than offered")
	case w.n < want.Size:
		return fmt.Errorf("ota: the download stopped at %d of %d bytes", w.n, want.Size)
	}
	return os.Rename(part, dst)
}

// counting counts bytes written and reports every megabyte.
type counting struct {
	w        io.Writer
	n, since int64
	report   func(int64)
}

func (c *counting) Write(p []byte) (int, error) {
	n, err := c.w.Write(p)
	c.n += int64(n)
	c.since += int64(n)
	if c.report != nil && c.since >= 1<<20 {
		c.since = 0
		c.report(c.n)
	}
	return n, err
}

// checksum reports whether the file at path is the bundle offered.
func checksum(path string, want devicewire.Bundle) (bool, error) {
	f, err := os.Open(path) //nolint:gosec // G304: a name built from the offer's checksum
	if err != nil {
		return false, err
	}
	defer func() { _ = f.Close() }()
	h := sha256.New()
	n, err := io.Copy(h, f)
	if err != nil {
		return false, err
	}
	return n == want.Size && hex.EncodeToString(h.Sum(nil)) == want.SHA256, nil
}
