package store_test

import (
	"context"
	"errors"
	"testing"

	"github.com/nexiq/signage/cloud/internal/store"
	"github.com/nexiq/signage/cloud/internal/testdb"
)

func TestRegisterDeviceEntersInventoryUnassigned(t *testing.T) {
	s := store.New(testdb.NewPools(t))

	d, err := s.RegisterDevice(context.Background(), "SN-1", "raspberry-pi-4", "")
	if err != nil {
		t.Fatalf("RegisterDevice: %v", err)
	}
	if d.Status != store.DeviceUnassigned {
		t.Fatalf("status = %q, want unassigned", d.Status)
	}
	if d.OrgID != "" {
		t.Fatalf("org_id = %q, want empty for fresh stock", d.OrgID)
	}
	if d.Serial != "SN-1" || d.Model != "raspberry-pi-4" {
		t.Fatalf("RegisterDevice returned %+v", d)
	}
}

func TestListInventoryFiltersByStatus(t *testing.T) {
	s := store.New(testdb.NewPools(t))
	ctx := context.Background()

	org, err := s.CreateOrg(ctx, "Acme", "acme")
	if err != nil {
		t.Fatalf("CreateOrg: %v", err)
	}
	free, err := s.RegisterDevice(ctx, "SN-FREE", "pi", "")
	if err != nil {
		t.Fatalf("RegisterDevice free: %v", err)
	}
	taken, err := s.RegisterDevice(ctx, "SN-TAKEN", "pi", "")
	if err != nil {
		t.Fatalf("RegisterDevice taken: %v", err)
	}
	if _, err := s.AssignDevice(ctx, taken.ID, org.ID, "", false); err != nil {
		t.Fatalf("AssignDevice: %v", err)
	}

	all, err := s.ListInventory(ctx, "")
	if err != nil {
		t.Fatalf("ListInventory all: %v", err)
	}
	if len(all) != 2 {
		t.Fatalf("ListInventory(all) returned %d devices, want 2", len(all))
	}

	unassigned, err := s.ListInventory(ctx, store.DeviceUnassigned)
	if err != nil {
		t.Fatalf("ListInventory unassigned: %v", err)
	}
	if len(unassigned) != 1 || unassigned[0].ID != free.ID {
		t.Fatalf("ListInventory(unassigned) = %+v, want only %s", unassigned, free.ID)
	}
}

func TestInventoryPageSearchesAndFiltersByOrganization(t *testing.T) {
	s := store.New(testdb.NewPools(t))
	ctx := context.Background()

	org, err := s.CreateOrg(ctx, "Acme", "acme")
	if err != nil {
		t.Fatalf("CreateOrg: %v", err)
	}
	for _, serial := range []string{"SN-100", "SN-200", "SN_300"} {
		if _, err := s.RegisterDevice(ctx, serial, "raspberry-pi-5", ""); err != nil {
			t.Fatalf("RegisterDevice %s: %v", serial, err)
		}
	}
	shipped, err := s.RegisterDevice(ctx, "SN-400", "raspberry-pi-4", "")
	if err != nil {
		t.Fatalf("RegisterDevice: %v", err)
	}
	if _, err := s.AssignDevice(ctx, shipped.ID, org.ID, "", false); err != nil {
		t.Fatalf("AssignDevice: %v", err)
	}

	serials := func(f store.InventoryFilter) []string {
		t.Helper()
		list, _, err := s.InventoryPage(ctx, f, nil, 50)
		if err != nil {
			t.Fatalf("InventoryPage(%+v): %v", f, err)
		}
		out := make([]string, len(list))
		for i, d := range list {
			out[i] = d.Serial
		}
		return out
	}
	for _, tc := range []struct {
		f    store.InventoryFilter
		want int
	}{
		{store.InventoryFilter{}, 4},
		{store.InventoryFilter{Query: "sn-2"}, 1},
		{store.InventoryFilter{Query: "pi-4"}, 1},
		// Wildcards are taken literally: "N_1" would otherwise match SN-100.
		{store.InventoryFilter{Query: "N_3"}, 1},
		{store.InventoryFilter{Query: "N_1"}, 0},
		{store.InventoryFilter{Query: "%"}, 0},
		{store.InventoryFilter{OrgID: org.ID}, 1},
		{store.InventoryFilter{OrgID: org.ID, Query: "SN-1"}, 0},
	} {
		if got := serials(tc.f); len(got) != tc.want {
			t.Errorf("%+v: %v, want %d", tc.f, got, tc.want)
		}
	}
}

func TestAssignDeviceDirectlyActivatesIt(t *testing.T) {
	s := store.New(testdb.NewPools(t))
	ctx := context.Background()

	org, err := s.CreateOrg(ctx, "Acme", "acme")
	if err != nil {
		t.Fatalf("CreateOrg: %v", err)
	}
	ws, err := s.CreateWorkspace(ctx, org.ID, "Lobby")
	if err != nil {
		t.Fatalf("CreateWorkspace: %v", err)
	}
	d, err := s.RegisterDevice(ctx, "SN-1", "pi", "")
	if err != nil {
		t.Fatalf("RegisterDevice: %v", err)
	}

	got, err := s.AssignDevice(ctx, d.ID, org.ID, ws.ID, false)
	if err != nil {
		t.Fatalf("AssignDevice: %v", err)
	}
	if got.OrgID != org.ID || got.WorkspaceID != ws.ID {
		t.Fatalf("assigned device = %+v, want org %s workspace %s", got, org.ID, ws.ID)
	}
	if got.Status != store.DeviceActive {
		t.Fatalf("status = %q, want active for a direct assignment", got.Status)
	}
}

func TestAssignDeviceForShippingWaitsToBeClaimed(t *testing.T) {
	s := store.New(testdb.NewPools(t))
	ctx := context.Background()

	org, err := s.CreateOrg(ctx, "Acme", "acme")
	if err != nil {
		t.Fatalf("CreateOrg: %v", err)
	}
	d, err := s.RegisterDevice(ctx, "SN-1", "pi", "")
	if err != nil {
		t.Fatalf("RegisterDevice: %v", err)
	}

	got, err := s.AssignDevice(ctx, d.ID, org.ID, "", true)
	if err != nil {
		t.Fatalf("AssignDevice: %v", err)
	}
	if got.Status != store.DeviceShipped {
		t.Fatalf("status = %q, want shipped", got.Status)
	}
	if got.OrgID != org.ID {
		t.Fatalf("org_id = %q, want %s", got.OrgID, org.ID)
	}
}

func TestAssignUnknownDeviceIsNotFound(t *testing.T) {
	s := store.New(testdb.NewPools(t))
	ctx := context.Background()

	org, err := s.CreateOrg(ctx, "Acme", "acme")
	if err != nil {
		t.Fatalf("CreateOrg: %v", err)
	}
	if _, err := s.AssignDevice(ctx, "dev_nope", org.ID, "", false); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("error = %v, want ErrNotFound", err)
	}
}

// A unit moved to another organization keeps nothing of the one it left.
func TestAssignDeviceToAnotherOrgClearsWhatItShowed(t *testing.T) {
	s := store.New(testdb.NewPools(t))
	ctx := context.Background()
	a, _ := s.CreateOrg(ctx, "A", "org-a")
	b, _ := s.CreateOrg(ctx, "B", "org-b")
	d, err := s.RegisterDevice(ctx, "SN-MOVE", "pi", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.AssignDevice(ctx, d.ID, a.ID, "", false); err != nil {
		t.Fatal(err)
	}
	if _, err := s.UpdateDevice(ctx, a.ID, d.ID, store.DevicePatch{Tags: &[]string{"lobby"}}); err != nil {
		t.Fatal(err)
	}
	// Reassigning within the same organization keeps its settings.
	same, err := s.AssignDevice(ctx, d.ID, a.ID, "", false)
	if err != nil || len(same.Tags) != 1 {
		t.Fatalf("reassign to the same org: %v, tags %v", err, same.Tags)
	}
	moved, err := s.AssignDevice(ctx, d.ID, b.ID, "", false)
	if err != nil {
		t.Fatalf("move to another org: %v", err)
	}
	if moved.OrgID != b.ID || moved.PlaylistID != "" || moved.LayoutID != "" || moved.GroupID != "" {
		t.Fatalf("after the move: %+v", moved)
	}
	if _, err := s.DeviceByID(ctx, a.ID, d.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("the old org still sees it: %v", err)
	}
}
