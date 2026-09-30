package store_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/nexiq/signage/cloud/internal/store"
)

func TestFleetSnapshotsAndActivations(t *testing.T) {
	f := newIDFixture(t)
	ctx := context.Background()
	s := f.s

	for i, serial := range []string{"SN-1", "SN-2", "SN-3"} {
		d, err := s.RegisterDevice(ctx, serial, "pi", "")
		if err != nil {
			t.Fatal(err)
		}
		org := f.acme
		if i == 2 {
			org = f.beta
		}
		if _, err := s.AssignDevice(ctx, d.ID, org.ID, "", false); err != nil {
			t.Fatal(err)
		}
	}
	// Shipped units are not in service yet.
	shipped, _ := s.RegisterDevice(ctx, "SN-4", "pi", "")
	if _, err := s.AssignDevice(ctx, shipped.ID, f.acme.ID, "", true); err != nil {
		t.Fatal(err)
	}

	// The top of this hour, so the second snapshot a minute on is in the
	// same hour whenever the test runs.
	now := time.Now().Truncate(time.Hour)
	if err := s.SnapshotFleet(ctx, now); err != nil {
		t.Fatal(err)
	}
	// A second run in the same hour changes nothing.
	if err := s.SnapshotFleet(ctx, now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	since := now.Add(-2 * time.Hour)
	platform, err := s.FleetHistory(ctx, "", since)
	if err != nil {
		t.Fatal(err)
	}
	if len(platform) != 1 || platform[0].Claimed != 4 || platform[0].Online != 0 {
		t.Fatalf("platform history = %+v, want one point of 4 claimed", platform)
	}
	acme, err := s.FleetHistory(ctx, f.acme.ID, since)
	if err != nil {
		t.Fatal(err)
	}
	if len(acme) != 1 || acme[0].Claimed != 3 {
		t.Fatalf("acme history = %+v, want 3 claimed", acme)
	}

	days, err := s.ActivationsPerDay(ctx, now.Add(-6*24*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if len(days) != 7 || days[6].Count != 3 || days[0].Count != 0 {
		t.Fatalf("activations = %+v, want 7 days ending with 3", days)
	}
	orgs, err := s.NewOrgsPerDay(ctx, now.Add(-2*24*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if len(orgs) != 3 || orgs[2].Count != 2 {
		t.Fatalf("new orgs = %+v, want 2 today", orgs)
	}

	if n, err := s.PurgeFleetSnapshots(ctx, now.Add(time.Hour)); err != nil || n != 3 {
		t.Fatalf("purge = %d, %v; want the platform row and two org rows", n, err)
	}
}

func TestDeleteWorkspace(t *testing.T) {
	f := newIDFixture(t)
	ctx := context.Background()
	s := f.s

	busy, _ := s.CreateWorkspace(ctx, f.acme.ID, "Lobby")
	empty, _ := s.CreateWorkspace(ctx, f.acme.ID, "Kitchen")
	d, _ := s.RegisterDevice(ctx, "SN-1", "pi", "")
	if _, err := s.AssignDevice(ctx, d.ID, f.acme.ID, busy.ID, false); err != nil {
		t.Fatal(err)
	}
	editor := f.account(t, "editor@acme.test", "")
	if _, err := s.AddMembership(ctx, f.acme.ID, editor.ID, store.RoleEditor, []string{empty.ID, busy.ID}); err != nil {
		t.Fatal(err)
	}

	if err := s.DeleteWorkspace(ctx, f.acme.ID, busy.ID); !errors.Is(err, store.ErrWorkspaceInUse) {
		t.Fatalf("busy workspace: %v, want ErrWorkspaceInUse", err)
	}
	if err := s.DeleteWorkspace(ctx, f.beta.ID, empty.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("another org's workspace: %v, want ErrNotFound", err)
	}
	if err := s.DeleteWorkspace(ctx, f.acme.ID, empty.ID); err != nil {
		t.Fatal(err)
	}
	m, err := s.MembershipOf(ctx, f.acme.ID, editor.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(m.WorkspaceIDs) != 1 || m.WorkspaceIDs[0] != busy.ID {
		t.Fatalf("scope = %v, want only %s", m.WorkspaceIDs, busy.ID)
	}

	renamed, err := s.RenameWorkspace(ctx, f.acme.ID, busy.ID, "Front of house")
	if err != nil || renamed.Name != "Front of house" {
		t.Fatalf("rename: %+v, %v", renamed, err)
	}
	if _, err := s.RenameWorkspace(ctx, f.beta.ID, busy.ID, "x"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("rename across orgs: %v", err)
	}
}
