package app_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"testing"
	"time"

	"github.com/johannesboyne/gofakes3"
	"github.com/johannesboyne/gofakes3/backend/s3mem"

	"github.com/nexiq/signage/cloud/internal/app"
	"github.com/nexiq/signage/cloud/internal/config"
	"github.com/nexiq/signage/cloud/internal/db"
	"github.com/nexiq/signage/cloud/internal/devicegw/devicetest"
	"github.com/nexiq/signage/cloud/internal/store"
	"github.com/nexiq/signage/cloud/internal/testdb"
	"github.com/nexiq/signage/protocol/devicewire"
)

// The media path across processes, as deployed: a picture is uploaded
// straight to storage through the API, converted by the media worker,
// published, and a screen downloads it by checksum through the gateway's
// short-lived link.
func TestMediaEndToEnd(t *testing.T) {
	png, err := exec.Command("ffmpeg", "-nostdin", "-hide_banner", "-loglevel", "error",
		"-f", "lavfi", "-i", "color=c=orange:size=640x360", "-frames:v", "1", "-c:v", "png", "-f", "image2pipe", "-").Output()
	if err != nil {
		t.Skip("needs ffmpeg:", err)
	}
	dbURL, platform := testdb.NewWithURL(t)
	ctx := context.Background()
	tenant, err := db.Open(ctx, dbURL, db.Options{MaxConns: 2})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(tenant.Close)
	s := store.New(platform, tenant)
	org, err := s.CreateOrg(ctx, "Acme", "acme")
	if err != nil {
		t.Fatal(err)
	}
	u, err := s.CreateAccount(ctx, store.NewAccount{Email: "admin@acme.test", Name: "Admin", PasswordHash: "x", EmailVerified: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddMembership(ctx, org.ID, u.ID, store.RoleAdmin, nil); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	token, _, err := s.CreateSession(ctx, store.NewSession{
		UserID: u.ID, Kind: store.KindMobile, Scope: store.ScopeOrg, OrgID: org.ID, Idle: time.Hour, TTL: time.Hour, MFAAt: &now,
	})
	if err != nil {
		t.Fatal(err)
	}

	s3 := httptest.NewServer(gofakes3.New(s3mem.New(), gofakes3.WithAutoBucket(true)).Server())
	t.Cleanup(s3.Close)
	withS3 := func(cfg *config.Config) {
		cfg.S3 = config.S3{
			Endpoint: s3.URL, PublicEndpoint: s3.URL, Region: "us-east-1", Bucket: "nexiq-e2e",
			AccessKey: "e2e", SecretKey: "e2e", PathStyle: true,
		}
		cfg.Media = config.Media{Concurrency: 1, WorkDir: t.TempDir()}
	}
	api := startWith(t, dbURL, "api-1", withS3, app.RoleAPI)
	gw := startWith(t, dbURL, "gw-1", withS3, app.RoleGateway)
	startWith(t, dbURL, "media-1", withS3, app.RoleMedia)
	c := console{t: t, base: api.url(), token: token}

	// 1. Upload: one part, straight to storage.
	var up struct {
		ID    string
		Media struct{ ID string }
		Parts []struct {
			Number int
			URL    string
		}
	}
	if st := c.call(http.MethodPost, "/v1/media/uploads",
		map[string]any{"name": "Promo", "size": len(png), "content_type": "image/png"}, &up); st != http.StatusCreated || len(up.Parts) != 1 {
		t.Fatalf("start upload: %d %+v", st, up)
	}
	req, _ := http.NewRequestWithContext(ctx, http.MethodPut, up.Parts[0].URL, bytes.NewReader(png))
	res, err := http.DefaultClient.Do(req)
	if err != nil || res.StatusCode != http.StatusOK {
		t.Fatalf("PUT part: %v %v", res, err)
	}
	_ = res.Body.Close()
	if st := c.call(http.MethodPost, "/v1/media/uploads/"+up.ID+"/complete",
		map[string]any{"parts": []map[string]any{{"number": 1, "etag": res.Header.Get("ETag")}}}, nil); st != http.StatusOK {
		t.Fatalf("complete: %d", st)
	}

	// 2. The media worker makes it ready.
	var item struct {
		Status string
		SHA256 string `json:"sha256"`
		Width  int
	}
	for deadline := time.Now().Add(60 * time.Second); item.Status != "ready"; time.Sleep(200 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("the item never became ready: %+v", item)
		}
		c.call(http.MethodGet, "/v1/media/"+up.Media.ID, nil, &item)
		if item.Status == "failed" {
			t.Fatalf("processing failed: %+v", item)
		}
	}
	sum := sha256.Sum256(png)
	if item.SHA256 != hex.EncodeToString(sum[:]) || item.Width != 640 {
		t.Fatalf("stored: %+v", item)
	}

	// 3. A screen, claimed, shown a playlist of it.
	d := devicetest.New(t)
	d.MustConnect(devicetest.URL(gw.url()))
	var code devicewire.PairingCode
	d.Expect(devicewire.TypePairingCode, &code)
	var dev struct{ ID string }
	if st := c.call(http.MethodPost, "/v1/devices/claim", map[string]string{"pairing_code": code.Code, "name": "Lobby"}, &dev); st != http.StatusOK {
		t.Fatalf("claim: %d", st)
	}
	var pl struct{ ID string }
	c.call(http.MethodPost, "/v1/playlists", map[string]any{"name": "Promo", "items": []map[string]any{{"asset_id": up.Media.ID, "duration_sec": 5}}}, &pl)
	c.call(http.MethodPost, "/v1/playlists/"+pl.ID+"/publish", nil, nil)
	if st := c.call(http.MethodPatch, "/v1/devices/"+dev.ID, map[string]any{"playlist_id": pl.ID}, nil); st != http.StatusOK {
		t.Fatalf("assign: %d", st)
	}
	var m *devicewire.Manifest
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(100 * time.Millisecond) {
		_, m = d.Manifest(gw.url(), "")
		if m != nil && len(m.Assets) == 1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("manifest without the asset: %+v", m)
		}
	}
	a := m.Assets[up.Media.ID]
	if a.SHA256 == nil || *a.SHA256 != item.SHA256 || a.URL != "/v1/device/assets/"+item.SHA256 {
		t.Fatalf("asset: %+v", a)
	}

	// 4. The screen downloads it: the gateway sends it to the storage link.
	req, _ = http.NewRequestWithContext(ctx, http.MethodGet, gw.url()+a.URL, nil)
	req.Header.Set("Authorization", "Bearer "+d.Welcome.AccessToken.Token)
	res, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := io.ReadAll(res.Body)
	_ = res.Body.Close()
	if res.StatusCode != http.StatusOK || !bytes.Equal(got, png) {
		t.Fatalf("download: %d, %d bytes", res.StatusCode, len(got))
	}
}
