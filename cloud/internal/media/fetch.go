package media

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"syscall"
	"time"
)

// Fetcher imports media from the web on someone's say-so: an SSRF target,
// so it only ever connects to public addresses. The check is on the address
// actually dialed (after DNS, for every redirect hop), so a name that
// resolves to the metadata service or the cluster network is refused too.
type Fetcher struct {
	client   *http.Client
	maxBytes int64
}

// NewFetcher returns a fetcher of files up to maxBytes. allowPrivate lets it
// reach private addresses: tests only.
func NewFetcher(maxBytes int64, allowPrivate bool) *Fetcher {
	dialer := &net.Dialer{
		Timeout: 10 * time.Second,
		Control: func(_, address string, _ syscall.RawConn) error {
			host, _, err := net.SplitHostPort(address)
			if err != nil {
				return err
			}
			ip, err := netip.ParseAddr(host)
			if err != nil {
				return err
			}
			if !allowPrivate && !Public(ip) {
				return fmt.Errorf("media: %s is not a public address", ip)
			}
			return nil
		},
	}
	transport := &http.Transport{
		// Never a proxy from the environment: it would dial for us, past
		// the address check.
		Proxy:                 nil,
		DialContext:           dialer.DialContext,
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: 30 * time.Second,
		MaxIdleConns:          4,
		IdleConnTimeout:       30 * time.Second,
	}
	return &Fetcher{
		maxBytes: maxBytes,
		client: &http.Client{
			Transport: transport,
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				if len(via) >= 5 {
					return errors.New("media: too many redirects")
				}
				if req.URL.Scheme != "http" && req.URL.Scheme != "https" {
					return fmt.Errorf("media: redirect to a %s URL", req.URL.Scheme)
				}
				return nil
			},
		},
	}
}

var extraPrivate = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),
	netip.MustParsePrefix("100.64.0.0/10"), // carrier-grade NAT
	netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("198.51.100.0/24"),
	netip.MustParsePrefix("203.0.113.0/24"),
	netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("64:ff9b::/96"), // NAT64 reaches IPv4 inside
	netip.MustParsePrefix("2001:db8::/32"),
}

// Public reports whether ip is an ordinary internet address.
func Public(ip netip.Addr) bool {
	ip = ip.Unmap()
	if !ip.IsValid() || ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() ||
		ip.IsInterfaceLocalMulticast() || ip.IsMulticast() || ip.IsUnspecified() {
		return false
	}
	for _, p := range extraPrivate {
		if p.Contains(ip) {
			return false
		}
	}
	return true
}

// Fetch copies the file at raw (http, https, or a data: URL from older app
// builds) to w, and returns its size.
func (f *Fetcher) Fetch(ctx context.Context, raw string, w io.Writer) (int64, error) {
	if rest, ok := cutPrefixFold(raw, "data:"); ok {
		return f.data(rest, w)
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return 0, refuse(ErrFetch, "not an http(s) URL")
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Minute)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return 0, refuse(ErrFetch, "%v", err)
	}
	req.Header.Set("User-Agent", "NEXIQ media importer (+https://nexiq.app)")
	res, err := f.client.Do(req)
	if err != nil {
		return 0, refuse(ErrFetch, "%v", err)
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return 0, refuse(ErrFetch, "the server answered %s", res.Status)
	}
	if res.ContentLength > f.maxBytes {
		return 0, refuse(ErrTooLarge, "%d bytes", res.ContentLength)
	}
	n, err := io.Copy(w, io.LimitReader(res.Body, f.maxBytes+1))
	if err != nil {
		return n, refuse(ErrFetch, "download: %v", err)
	}
	if n > f.maxBytes {
		return n, refuse(ErrTooLarge, "more than %d bytes", f.maxBytes)
	}
	return n, nil
}

// data decodes a data: URL's payload ("mime;base64,...", or percent-encoded).
func (f *Fetcher) data(rest string, w io.Writer) (int64, error) {
	meta, payload, ok := strings.Cut(rest, ",")
	if !ok {
		return 0, refuse(ErrFetch, "a data: URL without data")
	}
	var r io.Reader
	if strings.HasSuffix(strings.ToLower(meta), ";base64") {
		r = base64.NewDecoder(base64.StdEncoding, strings.NewReader(strings.TrimRight(payload, "\r\n")))
	} else {
		s, err := url.PathUnescape(payload)
		if err != nil {
			return 0, refuse(ErrFetch, "data: URL: %v", err)
		}
		r = strings.NewReader(s)
	}
	n, err := io.Copy(w, io.LimitReader(r, f.maxBytes+1))
	if err != nil {
		return n, refuse(ErrFetch, "data: URL: %v", err)
	}
	if n > f.maxBytes {
		return n, refuse(ErrTooLarge, "more than %d bytes", f.maxBytes)
	}
	return n, nil
}

func cutPrefixFold(s, prefix string) (string, bool) {
	if len(s) >= len(prefix) && strings.EqualFold(s[:len(prefix)], prefix) {
		return s[len(prefix):], true
	}
	return s, false
}
