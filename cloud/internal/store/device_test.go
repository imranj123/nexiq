package store_test

import (
	"context"
	"errors"
	"testing"

	"github.com/nexiq/signage/cloud/internal/store"
	"github.com/nexiq/signage/cloud/internal/store/contentdb"
	"github.com/nexiq/signage/cloud/internal/testdb"
)

// twoOrgs returns a store with Acme and Globex, each owning one active device.
func twoOrgs(t *testing.T) (*store.Store, *store.Organization, *store.Organization) {
	t.Helper()
	ctx := context.Background()
	s := store.New(testdb.NewPools(t))

	acme, err := s.CreateOrg(ctx, "Acme", "acme")
	if err != nil {
		t.Fatalf("CreateOrg acme: %v", err)
	}
	globex, err := s.CreateOrg(ctx, "Globex", "globex")
	if err != nil {
		t.Fatalf("CreateOrg globex: %v", err)
	}

	for _, spec := range []struct{ org, serial string }{
		{acme.ID, "SN-ACME-1"},
		{globex.ID, "SN-GLOBEX-1"},
	} {
		d, err := s.RegisterDevice(ctx, spec.serial, "raspberry-pi-4", "")
		if err != nil {
			t.Fatalf("RegisterDevice %s: %v", spec.serial, err)
		}
		if _, err := s.AssignDevice(ctx, d.ID, spec.org, "", false); err != nil {
			t.Fatalf("AssignDevice %s: %v", spec.serial, err)
		}
	}
	return s, acme, globex
}

func TestListDevicesReturnsOnlyOwnOrg(t *testing.T) {
	s, acme, _ := twoOrgs(t)

	got, err := s.ListDevices(context.Background(), acme.ID)
	if err != nil {
		t.Fatalf("ListDevices: %v", err)
	}
	if len(got) != 1 || got[0].Serial != "SN-ACME-1" {
		t.Fatalf("ListDevices(acme) = %+v, want only SN-ACME-1", got)
	}
}

func TestDeviceByIDRefusesAnotherOrgsDevice(t *testing.T) {
	s, acme, globex := twoOrgs(t)
	ctx := context.Background()

	globexDevices, err := s.ListDevices(ctx, globex.ID)
	if err != nil {
		t.Fatalf("ListDevices globex: %v", err)
	}
	victim := globexDevices[0]

	if _, err := s.DeviceByID(ctx, acme.ID, victim.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("acme reading a globex device: error = %v, want ErrNotFound", err)
	}
}

func TestDeviceByIDWithEmptyOrgSeesEverything(t *testing.T) {
	s, _, globex := twoOrgs(t)
	ctx := context.Background()

	globexDevices, err := s.ListDevices(ctx, globex.ID)
	if err != nil {
		t.Fatalf("ListDevices globex: %v", err)
	}

	got, err := s.DeviceByID(ctx, "", globexDevices[0].ID)
	if err != nil {
		t.Fatalf("master admin lookup: %v", err)
	}
	if got.Serial != "SN-GLOBEX-1" {
		t.Fatalf("DeviceByID master = %+v, want SN-GLOBEX-1", got)
	}
}

func TestUpdateDeviceRenamesOwnDevice(t *testing.T) {
	s, acme, _ := twoOrgs(t)
	ctx := context.Background()

	devices, err := s.ListDevices(ctx, acme.ID)
	if err != nil {
		t.Fatalf("ListDevices: %v", err)
	}
	name := "Lobby Left"

	got, err := s.UpdateDevice(ctx, acme.ID, devices[0].ID, store.DevicePatch{Name: &name})
	if err != nil {
		t.Fatalf("UpdateDevice: %v", err)
	}
	if got.Name != "Lobby Left" {
		t.Fatalf("name = %q, want Lobby Left", got.Name)
	}
}

func TestUpdateDeviceRefusesAnotherOrgsDevice(t *testing.T) {
	s, acme, globex := twoOrgs(t)
	ctx := context.Background()

	globexDevices, err := s.ListDevices(ctx, globex.ID)
	if err != nil {
		t.Fatalf("ListDevices globex: %v", err)
	}
	name := "Stolen"

	_, err = s.UpdateDevice(ctx, acme.ID, globexDevices[0].ID, store.DevicePatch{Name: &name})
	if !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("cross-org rename: error = %v, want ErrNotFound", err)
	}

	after, err := s.DeviceByID(ctx, globex.ID, globexDevices[0].ID)
	if err != nil {
		t.Fatalf("DeviceByID: %v", err)
	}
	if after.Name == "Stolen" {
		t.Fatal("a cross-org update modified the row anyway")
	}
}

func TestUnassignDeviceReturnsItToInventory(t *testing.T) {
	s, acme, _ := twoOrgs(t)
	ctx := context.Background()

	devices, err := s.ListDevices(ctx, acme.ID)
	if err != nil {
		t.Fatalf("ListDevices: %v", err)
	}
	if err := s.UnassignDevice(ctx, acme.ID, devices[0].ID); err != nil {
		t.Fatalf("UnassignDevice: %v", err)
	}

	back, err := s.DeviceByID(ctx, "", devices[0].ID)
	if err != nil {
		t.Fatalf("DeviceByID master: %v", err)
	}
	if back.OrgID != "" || back.Status != store.DeviceUnassigned {
		t.Fatalf("after unassign: org=%q status=%q, want empty org and unassigned", back.OrgID, back.Status)
	}
}

func TestUpdateDeviceAssignsAndClearsContent(t *testing.T) {
	s, acme, _ := twoOrgs(t)
	ctx := context.Background()

	devices, err := s.ListDevices(ctx, acme.ID)
	if err != nil {
		t.Fatalf("ListDevices: %v", err)
	}
	insertPlaylist(t, s, acme.ID, "pl_acme")

	got, err := s.UpdateDevice(ctx, acme.ID, devices[0].ID, store.DevicePatch{
		PlaylistID: store.OptionalID{Set: true, Value: "pl_acme"},
		Tags:       &[]string{"lobby", "north"},
	})
	if err != nil {
		t.Fatalf("assign playlist: %v", err)
	}
	if got.PlaylistID != "pl_acme" || len(got.Tags) != 2 {
		t.Fatalf("after assign: %+v, want playlist pl_acme and 2 tags", got)
	}

	got, err = s.UpdateDevice(ctx, acme.ID, devices[0].ID, store.DevicePatch{
		PlaylistID: store.OptionalID{Set: true, Value: ""},
	})
	if err != nil {
		t.Fatalf("clear playlist: %v", err)
	}
	if got.PlaylistID != "" || len(got.Tags) != 2 {
		t.Fatalf("after clear: %+v, want no playlist and tags untouched", got)
	}
}

func TestUpdateDeviceRefusesAnotherOrgsContent(t *testing.T) {
	s, acme, globex := twoOrgs(t)
	ctx := context.Background()

	devices, err := s.ListDevices(ctx, acme.ID)
	if err != nil {
		t.Fatalf("ListDevices: %v", err)
	}
	insertPlaylist(t, s, globex.ID, "pl_globex")
	ws, err := s.CreateWorkspace(ctx, globex.ID, "Globex HQ")
	if err != nil {
		t.Fatalf("CreateWorkspace: %v", err)
	}

	for name, patch := range map[string]store.DevicePatch{
		"globex playlist":  {PlaylistID: store.OptionalID{Set: true, Value: "pl_globex"}},
		"globex workspace": {WorkspaceID: store.OptionalID{Set: true, Value: ws.ID}},
		"missing layout":   {LayoutID: store.OptionalID{Set: true, Value: "lay_nope"}},
	} {
		if _, err := s.UpdateDevice(ctx, acme.ID, devices[0].ID, patch); !errors.Is(err, store.ErrInvalidReference) {
			t.Fatalf("%s: error = %v, want ErrInvalidReference", name, err)
		}
	}
	after, err := s.DeviceByID(ctx, acme.ID, devices[0].ID)
	if err != nil {
		t.Fatalf("DeviceByID: %v", err)
	}
	if after.PlaylistID != "" || after.WorkspaceID != "" || after.LayoutID != "" {
		t.Fatalf("a refused patch changed the device: %+v", after)
	}
}

// insertPlaylist adds an empty draft playlist to orgID.
func insertPlaylist(t *testing.T, s *store.Store, orgID, id string) {
	t.Helper()
	err := s.Content(context.Background(), orgID, func(q *contentdb.Queries) error {
		_, err := q.InsertPlaylist(context.Background(), contentdb.InsertPlaylistParams{OrgID: orgID, ID: id, Name: "Menu"})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}
