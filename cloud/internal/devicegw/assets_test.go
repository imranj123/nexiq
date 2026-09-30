package devicegw_test

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/nexiq/signage/cloud/internal/devicegw"
	"github.com/nexiq/signage/cloud/internal/devicegw/devicetest"
	"github.com/nexiq/signage/cloud/internal/storage"
	"github.com/nexiq/signage/cloud/internal/storage/storagetest"
)

// A device downloads its organization's stored files through a short-lived
// link, by checksum; another organization's file is not found, and nothing
// is served without the device's token.
func TestADeviceDownloadsOnlyItsOrganizationsFiles(t *testing.T) {
	c := newCluster(t)
	objects := storagetest.New(t)
	r := c.replica(t, "gw-1", func(o *devicegw.Options) { o.Objects = objects })
	ctx := context.Background()
	d := devicetest.New(t)
	c.pairAndClaim(t, r, d, c.acme)

	mine, theirs := strings.Repeat("a", 64), strings.Repeat("b", 64)
	for _, f := range []struct{ org, id, sha string }{{c.acme.ID, "med_a", mine}, {c.other.ID, "med_b", theirs}} {
		if _, err := c.pool.Exec(ctx, `INSERT INTO media_assets (org_id, id, name, kind, status, sha256) VALUES ($1, $2, 'x', 'image', 'ready', $3)`, f.org, f.id, f.sha); err != nil {
			t.Fatal(err)
		}
		if _, err := c.pool.Exec(ctx, `INSERT INTO media_renditions (org_id, media_id, profile, sha256, size, content_type) VALUES ($1, $2, 'image', $3, 5, 'image/png')`, f.org, f.id, f.sha); err != nil {
			t.Fatal(err)
		}
		if err := objects.Put(ctx, storage.MediaKey(f.org, f.sha), strings.NewReader("pixel"), 5, "image/png"); err != nil {
			t.Fatal(err)
		}
	}
	noRedirect := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	get := func(sha, token string) *http.Response {
		t.Helper()
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, r.srv.URL+"/v1/device/assets/"+sha, nil)
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		res, err := noRedirect.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = res.Body.Close()
		return res
	}
	token := d.Welcome.AccessToken.Token

	res := get(mine, token)
	loc := res.Header.Get("Location")
	if res.StatusCode != http.StatusFound || !strings.Contains(loc, "/media/"+c.acme.ID+"/"+mine) || !strings.Contains(loc, "X-Amz-Signature=") {
		t.Fatalf("own file: %d %q", res.StatusCode, loc)
	}
	body, err := http.Get(loc) //nolint:noctx // test
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(body.Body)
	_ = body.Body.Close()
	if string(b) != "pixel" {
		t.Fatalf("followed the link: %q", b)
	}
	if res := get(theirs, token); res.StatusCode != http.StatusNotFound {
		t.Fatalf("another organization's file: %d", res.StatusCode)
	}
	if res := get(mine, ""); res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("no token: %d", res.StatusCode)
	}
	if res := get("..%2F..%2Fsecret", token); res.StatusCode != http.StatusNotFound {
		t.Fatalf("not a checksum: %d", res.StatusCode)
	}
}
