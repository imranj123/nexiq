package store_test

import (
	"context"
	"errors"
	"testing"

	"github.com/nexiq/signage/cloud/internal/store"
	"github.com/nexiq/signage/cloud/internal/testdb"
)

func TestCreateAndFetchOrgBySlug(t *testing.T) {
	s := store.New(testdb.NewPools(t))
	ctx := context.Background()

	created, err := s.CreateOrg(ctx, "Acme Coffee", "acme")
	if err != nil {
		t.Fatalf("CreateOrg: %v", err)
	}
	if created.Slug != "acme" || created.Name != "Acme Coffee" {
		t.Fatalf("CreateOrg returned %+v", created)
	}
	if created.Status != "active" {
		t.Fatalf("new org status = %q, want active", created.Status)
	}

	found, err := s.OrgBySlug(ctx, "acme")
	if err != nil {
		t.Fatalf("OrgBySlug: %v", err)
	}
	if found.ID != created.ID {
		t.Fatalf("OrgBySlug returned id %q, want %q", found.ID, created.ID)
	}
}

func TestOrgBySlugUnknownReturnsErrNotFound(t *testing.T) {
	s := store.New(testdb.NewPools(t))

	_, err := s.OrgBySlug(context.Background(), "nope")
	if !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("OrgBySlug(unknown) error = %v, want ErrNotFound", err)
	}
}

func TestCreateOrgRejectsDuplicateSlug(t *testing.T) {
	s := store.New(testdb.NewPools(t))
	ctx := context.Background()

	if _, err := s.CreateOrg(ctx, "Acme", "acme"); err != nil {
		t.Fatalf("first CreateOrg: %v", err)
	}
	_, err := s.CreateOrg(ctx, "Acme Two", "acme")
	if !errors.Is(err, store.ErrSlugTaken) {
		t.Fatalf("duplicate CreateOrg error = %v, want ErrSlugTaken", err)
	}
}

func TestListWorkspacesIsScopedToOneOrg(t *testing.T) {
	s := store.New(testdb.NewPools(t))
	ctx := context.Background()

	acme, err := s.CreateOrg(ctx, "Acme", "acme")
	if err != nil {
		t.Fatalf("CreateOrg acme: %v", err)
	}
	globex, err := s.CreateOrg(ctx, "Globex", "globex")
	if err != nil {
		t.Fatalf("CreateOrg globex: %v", err)
	}

	if _, err := s.CreateWorkspace(ctx, acme.ID, "Lobby"); err != nil {
		t.Fatalf("CreateWorkspace acme: %v", err)
	}
	if _, err := s.CreateWorkspace(ctx, globex.ID, "Warehouse"); err != nil {
		t.Fatalf("CreateWorkspace globex: %v", err)
	}

	got, err := s.ListWorkspaces(ctx, acme.ID)
	if err != nil {
		t.Fatalf("ListWorkspaces: %v", err)
	}
	if len(got) != 1 || got[0].Name != "Lobby" {
		t.Fatalf("ListWorkspaces(acme) = %+v, want exactly the Lobby workspace", got)
	}
}
