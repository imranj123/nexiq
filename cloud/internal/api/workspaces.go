package api

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/danielgtaylor/huma/v2"

	"github.com/nexiq/signage/cloud/internal/store"
)

// WorkspaceWrite names a workspace.
type WorkspaceWrite struct {
	Name string `json:"name" minLength:"1" maxLength:"120"`
}

func (s *server) registerWorkspaces(api huma.API) {
	huma.Register(api, operation("create-workspace", http.MethodPost, "/v1/workspaces",
		"Create a workspace", "workspaces", withStatus(http.StatusCreated)), s.createWorkspace)
	huma.Register(api, operation("update-workspace", http.MethodPatch, "/v1/workspaces/{id}",
		"Rename a workspace", "workspaces", withErrors(http.StatusNotFound)), s.renameWorkspace)
	huma.Register(api, operation("delete-workspace", http.MethodDelete, "/v1/workspaces/{id}",
		"Delete an empty workspace", "workspaces", withStatus(http.StatusNoContent),
		withErrors(http.StatusNotFound, http.StatusConflict)), s.deleteWorkspace)
}

func (s *server) createWorkspace(ctx context.Context, in *struct{ Body WorkspaceWrite }) (*bodyOut[Workspace], error) {
	var out Workspace
	err := s.store.InTx(ctx, func(tx *store.Store) error {
		ws, err := tx.CreateWorkspace(ctx, orgID(ctx), strings.TrimSpace(in.Body.Name))
		if err != nil {
			return err
		}
		out = toWorkspace(ws)
		return s.auditIn(ctx, tx, ws.OrgID, "workspace.created", "workspace", ws.ID, map[string]any{"name": ws.Name})
	})
	if err != nil {
		return nil, err
	}
	return &bodyOut[Workspace]{Body: out}, nil
}

func (s *server) renameWorkspace(ctx context.Context, in *struct {
	ID   string `path:"id" maxLength:"128"`
	Body WorkspaceWrite
},
) (*bodyOut[Workspace], error) {
	ws, err := s.store.RenameWorkspace(ctx, orgID(ctx), in.ID, strings.TrimSpace(in.Body.Name))
	if errors.Is(err, store.ErrNotFound) {
		return nil, notFound("The workspace")
	}
	if err != nil {
		return nil, err
	}
	if err := s.audit(ctx, "workspace.renamed", "workspace", ws.ID, map[string]any{"name": ws.Name}); err != nil {
		return nil, err
	}
	return &bodyOut[Workspace]{Body: toWorkspace(ws)}, nil
}

func (s *server) deleteWorkspace(ctx context.Context, in *idInput) (*struct{}, error) {
	err := s.store.DeleteWorkspace(ctx, orgID(ctx), in.ID)
	switch {
	case errors.Is(err, store.ErrNotFound):
		return nil, notFound("The workspace")
	case errors.Is(err, store.ErrWorkspaceInUse):
		return nil, problem(http.StatusConflict, CodeWorkspaceInUse, "Move its screens to another workspace first.")
	case err != nil:
		return nil, err
	}
	return nil, s.audit(ctx, "workspace.deleted", "workspace", in.ID, nil)
}

func (s *server) listWorkspaces(ctx context.Context, in *PageParams) (*PageOutput[Workspace], error) {
	after, err := in.after()
	if err != nil {
		return nil, err
	}
	list, next, err := s.store.WorkspacePage(ctx, orgID(ctx), after, in.limit())
	if err != nil {
		return nil, err
	}
	out := make([]Workspace, len(list))
	for i, w := range list {
		out[i] = toWorkspace(w)
	}
	return pageOf(out, next), nil
}
