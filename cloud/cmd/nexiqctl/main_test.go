package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nexiq/signage/cloud/internal/auth"
	"github.com/nexiq/signage/cloud/internal/storage/storagetest"
	"github.com/nexiq/signage/cloud/internal/store"
	"github.com/nexiq/signage/cloud/internal/testdb"
)

func TestCreatePlatformAdmin(t *testing.T) {
	s := store.New(testdb.NewPools(t))
	ctx := context.Background()

	if _, err := createPlatformAdmin(ctx, s, "boss@nexiq.app", "short", "Boss"); !errors.Is(err, auth.ErrWeakPassword) {
		t.Fatalf("weak password: %v", err)
	}
	created, err := createPlatformAdmin(ctx, s, "boss@nexiq.app", "correct horse battery", "Boss")
	if err != nil {
		t.Fatalf("createPlatformAdmin: %v", err)
	}
	if created.PlatformRole != store.PlatformAdmin || created.EmailVerifiedAt == nil || created.MFAEnabled() {
		t.Fatalf("created %+v", created)
	}
	found, err := s.UserByEmail(ctx, "boss@nexiq.app")
	if err != nil {
		t.Fatal(err)
	}
	if ok, err := auth.VerifyPassword("correct horse battery", found.PasswordHash); err != nil || !ok {
		t.Fatalf("stored hash does not verify: %v", err)
	}
	if _, err := createPlatformAdmin(ctx, s, "BOSS@nexiq.app", "another good password", "Boss"); !errors.Is(err, store.ErrEmailTaken) {
		t.Fatalf("duplicate: %v", err)
	}
}

func TestSeedDemoCreatesEveryRole(t *testing.T) {
	s := store.New(testdb.NewPools(t))
	ctx := context.Background()
	box, err := auth.NewSecretBox(make([]byte, 32))
	if err != nil {
		t.Fatal(err)
	}
	if err := seedDemo(ctx, s, box); err != nil {
		t.Fatalf("seedDemo: %v", err)
	}
	org, err := s.OrgBySlug(ctx, "acme")
	if err != nil {
		t.Fatal(err)
	}
	members, err := s.ListMembers(ctx, org.ID)
	if err != nil || len(members) != len(demoMembers) {
		t.Fatalf("members %v %v", members, err)
	}
	owner, _ := s.UserByEmail(ctx, "owner@acme.test")
	secret, err := box.Open(owner.MFASecret, "totp")
	if err != nil || secret != DemoTOTPSecret || !owner.MFAEnabled() {
		t.Fatalf("owner MFA: %q %v", secret, err)
	}
	if ok, _ := auth.VerifyPassword(DemoPassword, owner.PasswordHash); !ok {
		t.Fatal("demo password does not verify")
	}
}

func TestReadPasswordTakesTheFirstLine(t *testing.T) {
	for in, want := range map[string]string{
		"s3cret\n":          "s3cret",
		"s3cret\r\nignored": "s3cret",
		"no-newline":        "no-newline",
	} {
		got, err := readPassword(strings.NewReader(in))
		if err != nil || got != want {
			t.Errorf("readPassword(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	if _, err := readPassword(strings.NewReader("\n")); err == nil {
		t.Error("an empty password was accepted")
	}
}

func TestImportReleaseRegistersABundleReady(t *testing.T) {
	s := store.New(testdb.NewPools(t))
	objects := storagetest.New(t)
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "b.raucb")
	body := []byte("a verity bundle")
	if err := os.WriteFile(path, body, 0o600); err != nil {
		t.Fatal(err)
	}
	n := store.NewRelease{Version: "2026.10.0", Compatible: "nexiq-signage-rpi4_64", Channel: store.ChannelDev}
	rel, err := importRelease(ctx, s, objects, path, n)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(body)
	if rel.Status != store.ReleaseReady || rel.SHA256 != hex.EncodeToString(sum[:]) || rel.Size != int64(len(body)) {
		t.Fatalf("release %+v", rel)
	}
	if o, err := objects.Head(ctx, rel.BundleKey); err != nil || o.Size != int64(len(body)) {
		t.Fatalf("stored: %+v %v", o, err)
	}
	if _, err := importRelease(ctx, s, objects, path, n); !errors.Is(err, store.ErrReleaseExists) {
		t.Fatalf("again: %v", err)
	}
}

func TestSeedReviewIsRepeatableAndResetsThePassword(t *testing.T) {
	s := store.New(testdb.NewPools(t))
	ctx := context.Background()
	org, err := seedReview(ctx, s, "review@nexiq.app", "first review passphrase")
	if err != nil {
		t.Fatal(err)
	}
	if org.Slug != ReviewSlug || org.Plan != "enterprise" || org.MFARequired {
		t.Fatalf("org %+v", org)
	}
	// Someone changed the role and the password; running it again puts both back.
	u, _ := s.UserByEmail(ctx, "review@nexiq.app")
	if _, err := s.UpdateMembership(ctx, org.ID, u.ID, store.RoleViewer, nil); err != nil {
		t.Fatal(err)
	}
	again, err := seedReview(ctx, s, "review@nexiq.app", "second review passphrase")
	if err != nil || again.ID != org.ID {
		t.Fatalf("again: %+v %v", again, err)
	}
	u, _ = s.UserByEmail(ctx, "review@nexiq.app")
	if ok, _ := auth.VerifyPassword("second review passphrase", u.PasswordHash); !ok {
		t.Fatal("the password was not reset")
	}
	if m, err := s.MembershipOf(ctx, org.ID, u.ID); err != nil || m.Role != store.RoleAdmin || u.MFAEnabled() {
		t.Fatalf("membership %+v %v", m, err)
	}
	if orgs, _ := s.OrgsOfUser(ctx, u.ID); len(orgs) != 1 {
		t.Fatalf("%d organizations", len(orgs))
	}
	if _, err := createPlatformAdmin(ctx, s, "staff@nexiq.app", "a staff passphrase here", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := seedReview(ctx, s, "staff@nexiq.app", "another review passphrase"); err == nil {
		t.Fatal("made staff the reviewer")
	}
}
