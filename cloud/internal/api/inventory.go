package api

import (
	"context"
	"encoding/base64"
	"errors"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/nexiq/signage/cloud/internal/store"
	"github.com/nexiq/signage/protocol/devicewire"
)

// The fleet inventory: every unit NEXIQ ships, before and after a customer
// claims it. Master admins only; the platform console (P4) is its client.

type inventoryListInput struct {
	PageParams
	Status string `query:"status" enum:"unassigned,shipped,pairing,active,retired" doc:"Only units in this state."`
	OrgID  string `query:"org_id" maxLength:"64" doc:"Only units shipped to or claimed by this organization."`
	Q      string `query:"q" maxLength:"100" doc:"Match the serial, name, model or id."`
}

type inventoryOutput struct{ Body InventoryDevice }

type registerInput struct{ Body RegisterRequest }

type assignInput struct {
	ID   string `path:"id" maxLength:"128" doc:"The unit's id."`
	Body AssignRequest
}

func (s *server) registerInventory(api huma.API) {
	huma.Register(api, operation("list-inventory", http.MethodGet, "/v1/inventory/devices",
		"List the fleet inventory", "inventory"), s.listInventory)
	huma.Register(api, operation("register-inventory-device", http.MethodPost, "/v1/inventory/devices",
		"Register a unit", "inventory", withStatus(http.StatusCreated)), s.registerInventoryDevice)
	huma.Register(api, operation("assign-inventory-device", http.MethodPost, "/v1/inventory/devices/{id}/assign",
		"Assign a unit to an organization", "inventory", withErrors(http.StatusNotFound)), s.assignInventoryDevice)
	huma.Register(api, operation("get-inventory-device", http.MethodGet, "/v1/inventory/devices/{id}",
		"One unit, whichever organization holds it", "inventory", withErrors(http.StatusNotFound)), s.getInventoryDevice)
	huma.Register(api, operation("unassign-inventory-device", http.MethodPost, "/v1/inventory/devices/{id}/unassign",
		"Take a unit back into inventory", "inventory", withErrors(http.StatusNotFound)), s.unassignInventoryDevice)
	huma.Register(api, operation("retire-inventory-device", http.MethodPost, "/v1/inventory/devices/{id}/retire",
		"Take a unit out of service for good", "inventory", withErrors(http.StatusNotFound)), s.retireInventoryDevice)
}

func (s *server) getInventoryDevice(ctx context.Context, in *idInput) (*inventoryOutput, error) {
	dev, err := s.store.InventoryDevice(ctx, in.ID)
	if errors.Is(err, store.ErrNotFound) {
		return nil, notFound("The unit")
	}
	if err != nil {
		return nil, err
	}
	return &inventoryOutput{Body: toInventoryDevice(dev)}, nil
}

// inventoryChange applies a lifecycle change to a unit and records it
// against the organization that held it.
func (s *server) inventoryChange(ctx context.Context, id, action string,
	change func(tx *store.Store) (*store.Device, error),
) (*inventoryOutput, error) {
	before, err := s.store.InventoryDevice(ctx, id)
	if errors.Is(err, store.ErrNotFound) {
		return nil, notFound("The unit")
	}
	if err != nil {
		return nil, err
	}
	var dev *store.Device
	err = s.store.InTx(ctx, func(tx *store.Store) error {
		if dev, err = change(tx); err != nil {
			return err
		}
		return s.auditIn(ctx, tx, before.OrgID, action, "device", id,
			map[string]any{"serial": before.Serial, "from_status": before.Status})
	})
	if errors.Is(err, store.ErrNotFound) {
		return nil, problem(http.StatusConflict, CodeConflict, "A retired unit stays retired.")
	}
	if err != nil {
		return nil, err
	}
	if s.link != nil {
		if err := s.link.Release(ctx, id); err != nil {
			s.log.WarnContext(ctx, "close released device's socket", "device_id", id, "err", err)
		}
	}
	return &inventoryOutput{Body: toInventoryDevice(dev)}, nil
}

func (s *server) unassignInventoryDevice(ctx context.Context, in *idInput) (*inventoryOutput, error) {
	return s.inventoryChange(ctx, in.ID, "device.unassigned", func(tx *store.Store) (*store.Device, error) {
		return tx.ReturnToInventory(ctx, in.ID)
	})
}

func (s *server) retireInventoryDevice(ctx context.Context, in *idInput) (*inventoryOutput, error) {
	return s.inventoryChange(ctx, in.ID, "device.retired", func(tx *store.Store) (*store.Device, error) {
		return tx.RetireDevice(ctx, in.ID)
	})
}

func (s *server) listInventory(ctx context.Context, in *inventoryListInput) (*PageOutput[InventoryDevice], error) {
	after, err := in.after()
	if err != nil {
		return nil, err
	}
	list, next, err := s.store.InventoryPage(ctx, store.InventoryFilter{Status: in.Status, OrgID: in.OrgID, Query: in.Q}, after, in.limit())
	if errors.Is(err, store.ErrBadCursor) {
		return nil, badCursor()
	}
	if err != nil {
		return nil, err
	}
	out := make([]InventoryDevice, len(list))
	for i, d := range list {
		out[i] = toInventoryDevice(d)
	}
	return pageOf(out, next), nil
}

func (s *server) registerInventoryDevice(ctx context.Context, in *registerInput) (*inventoryOutput, error) {
	b := in.Body
	var (
		dev *store.Device
		err error
	)
	if b.PublicKey != "" {
		key, derr := base64.StdEncoding.DecodeString(b.PublicKey)
		if derr != nil {
			return nil, problem(http.StatusBadRequest, CodeBadRequest, "The public key is not base64.")
		}
		dev, err = s.store.RegisterDeviceKey(ctx, key, b.Serial, b.Model, caller(ctx).User().ID)
		if errors.Is(err, devicewire.ErrBadKey) {
			return nil, problem(http.StatusBadRequest, CodeBadRequest, "The public key is not a P-256 key (DER, base64).")
		}
	} else {
		dev, err = s.store.RegisterDevice(ctx, b.Serial, b.Model, caller(ctx).User().ID)
	}
	switch {
	case errors.Is(err, store.ErrSerialTaken):
		return nil, problem(http.StatusConflict, CodeConflict, "A unit with this serial is already registered.")
	case errors.Is(err, store.ErrKeyTaken):
		return nil, problem(http.StatusConflict, CodeConflict, "A unit with this key is already registered.")
	}
	if err != nil {
		return nil, err
	}
	return &inventoryOutput{Body: toInventoryDevice(dev)}, nil
}

func (s *server) assignInventoryDevice(ctx context.Context, in *assignInput) (*inventoryOutput, error) {
	dev, err := s.store.AssignDevice(ctx, in.ID, in.Body.OrgID, in.Body.WorkspaceID, in.Body.Ship)
	if errors.Is(err, store.ErrNotFound) {
		return nil, notFound("The unit")
	}
	if err != nil {
		return nil, err
	}
	return &inventoryOutput{Body: toInventoryDevice(dev)}, nil
}

func toInventoryDevice(d *store.Device) InventoryDevice {
	return InventoryDevice{Device: toDevice(d), OrgID: nonEmpty(d.OrgID), RegisteredBy: d.RegisteredBy}
}
