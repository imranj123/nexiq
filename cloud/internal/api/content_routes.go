package api

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
)

// registerCatalog registers the content operations (content_*.go).
func (s *server) registerCatalog(api huma.API) {
	huma.Register(api, operation("list-workspaces", http.MethodGet, "/v1/workspaces",
		"List workspaces", "workspaces"), s.listWorkspaces)

	created := []opOption{withStatus(http.StatusCreated), withErrors(http.StatusBadRequest)}
	changed := []opOption{withErrors(http.StatusBadRequest, http.StatusNotFound, http.StatusPreconditionFailed)}
	removed := []opOption{withStatus(http.StatusNoContent), withErrors(http.StatusNotFound, http.StatusConflict, http.StatusPreconditionFailed)}
	fetched := []opOption{withErrors(http.StatusNotFound)}

	// Playlists
	huma.Register(api, operation("list-playlists", http.MethodGet, "/v1/playlists", "List playlists", "playlists"), s.listPlaylists)
	huma.Register(api, operation("create-playlist", http.MethodPost, "/v1/playlists", "Create a playlist (a draft)", "playlists", created...), s.createPlaylist)
	huma.Register(api, operation("get-playlist", http.MethodGet, "/v1/playlists/{id}", "Get a playlist", "playlists", fetched...), s.getPlaylist)
	huma.Register(api, operation("update-playlist", http.MethodPatch, "/v1/playlists/{id}",
		"Change a playlist's working copy (screens keep the published one)", "playlists", changed...), s.updatePlaylist)
	huma.Register(api, operation("delete-playlist", http.MethodDelete, "/v1/playlists/{id}", "Delete a playlist nothing shows", "playlists", removed...), s.deletePlaylist)
	huma.Register(api, operation("publish-playlist", http.MethodPost, "/v1/playlists/{id}/publish",
		"Publish a playlist to the screens showing it", "playlists", changed...), s.publishPlaylistOp)

	// Media and folders
	huma.Register(api, operation("list-media-assets", http.MethodGet, "/v1/media", "List media", "media"), s.listMedia)
	huma.Register(api, operation("create-media-asset", http.MethodPost, "/v1/media", "Add media from a URL (imported once)", "media",
		append([]opOption{withMaxBody(17 << 20)}, created...)...), s.createMedia)
	uploads := []opOption{withErrors(http.StatusBadRequest, http.StatusNotFound, http.StatusServiceUnavailable)}
	huma.Register(api, operation("create-media-upload", http.MethodPost, "/v1/media/uploads",
		"Start uploading a file straight to storage", "media",
		append([]opOption{withStatus(http.StatusCreated), withErrors(http.StatusRequestEntityTooLarge)}, uploads...)...), s.createMediaUpload)
	huma.Register(api, operation("sign-media-upload-parts", http.MethodPost, "/v1/media/uploads/{id}/parts",
		"Sign more part URLs for an upload", "media", uploads...), s.signUploadParts)
	huma.Register(api, operation("complete-media-upload", http.MethodPost, "/v1/media/uploads/{id}/complete",
		"Finish an upload and process the file", "media", uploads...), s.completeMediaUpload)
	huma.Register(api, operation("abort-media-upload", http.MethodDelete, "/v1/media/uploads/{id}",
		"Cancel an upload", "media", withStatus(http.StatusNoContent), withErrors(http.StatusNotFound)), s.abortMediaUpload)
	huma.Register(api, operation("get-media-asset", http.MethodGet, "/v1/media/{id}", "Get a media asset", "media", fetched...), s.getMedia)
	huma.Register(api, operation("update-media-asset", http.MethodPatch, "/v1/media/{id}", "Rename, tag or file a media asset", "media", changed...), s.updateMedia)
	huma.Register(api, operation("delete-media-asset", http.MethodDelete, "/v1/media/{id}", "Delete media nothing shows", "media", removed...), s.deleteMedia)

	huma.Register(api, operation("list-folders", http.MethodGet, "/v1/folders", "List folders", "folders"), s.listFolders)
	huma.Register(api, operation("create-folder", http.MethodPost, "/v1/folders", "Create a folder", "folders", created...), s.createFolder)
	huma.Register(api, operation("get-folder", http.MethodGet, "/v1/folders/{id}", "Get a folder", "folders", fetched...), s.getFolder)
	huma.Register(api, operation("update-folder", http.MethodPatch, "/v1/folders/{id}", "Rename a folder", "folders", changed...), s.updateFolder)
	huma.Register(api, operation("delete-folder", http.MethodDelete, "/v1/folders/{id}",
		"Delete a folder, moving its media to the top level", "folders", removed...), s.deleteFolder)

	// Layouts
	huma.Register(api, operation("list-layouts", http.MethodGet, "/v1/layouts",
		"List layouts, starting with the built-in templates", "layouts"), s.listLayouts)
	huma.Register(api, operation("create-layout", http.MethodPost, "/v1/layouts", "Create a layout (a draft)", "layouts", created...), s.createLayout)
	huma.Register(api, operation("get-layout", http.MethodGet, "/v1/layouts/{id}", "Get a layout", "layouts", fetched...), s.getLayout)
	huma.Register(api, operation("update-layout", http.MethodPatch, "/v1/layouts/{id}",
		"Change a layout's working copy (screens keep the published one)", "layouts",
		append([]opOption{withErrors(http.StatusForbidden)}, changed...)...), s.updateLayout)
	huma.Register(api, operation("delete-layout", http.MethodDelete, "/v1/layouts/{id}", "Delete a layout no screen shows", "layouts",
		append([]opOption{withErrors(http.StatusForbidden)}, removed...)...), s.deleteLayout)
	huma.Register(api, operation("publish-layout", http.MethodPost, "/v1/layouts/{id}/publish",
		"Publish a layout to the screens showing it", "layouts",
		append([]opOption{withErrors(http.StatusForbidden)}, changed...)...), s.publishLayoutOp)
	huma.Register(api, operation("duplicate-layout", http.MethodPost, "/v1/layouts/{id}/duplicate",
		"Copy a layout (a template, typically) into an editable one", "layouts",
		withStatus(http.StatusCreated), withErrors(http.StatusNotFound)), s.duplicateLayout)

	// Products and menus
	huma.Register(api, operation("list-products", http.MethodGet, "/v1/products", "List products", "menus"), s.listProducts)
	huma.Register(api, operation("create-product", http.MethodPost, "/v1/products", "Add a product", "menus", created...), s.createProduct)
	huma.Register(api, operation("get-product", http.MethodGet, "/v1/products/{id}", "Get a product", "menus", fetched...), s.getProduct)
	huma.Register(api, operation("update-product", http.MethodPatch, "/v1/products/{id}",
		"Change a product (published menus that include it are published again)", "menus", changed...), s.updateProduct)
	huma.Register(api, operation("delete-product", http.MethodDelete, "/v1/products/{id}", "Delete a product no menu includes", "menus", removed...), s.deleteProduct)
	huma.Register(api, operation("set-product-offer", http.MethodPut, "/v1/products/{id}/offer",
		"Set the offer shown for a product", "menus", changed...), s.setOffer)
	huma.Register(api, operation("clear-product-offer", http.MethodDelete, "/v1/products/{id}/offer",
		"Clear a product's offer", "menus", withErrors(http.StatusNotFound)), s.clearOffer)
	huma.Register(api, operation("set-product-upsell", http.MethodPut, "/v1/products/{id}/upsell",
		"Set the products suggested beside this one", "menus", changed...), s.setUpsell)

	huma.Register(api, operation("list-menus", http.MethodGet, "/v1/menus", "List menus", "menus"), s.listMenus)
	huma.Register(api, operation("create-menu", http.MethodPost, "/v1/menus", "Create a menu (a draft)", "menus", created...), s.createMenu)
	huma.Register(api, operation("get-menu", http.MethodGet, "/v1/menus/{id}", "Get a menu", "menus", fetched...), s.getMenu)
	huma.Register(api, operation("update-menu", http.MethodPatch, "/v1/menus/{id}",
		"Change a menu's working copy (screens keep the published one)", "menus", changed...), s.updateMenu)
	huma.Register(api, operation("delete-menu", http.MethodDelete, "/v1/menus/{id}", "Delete a menu", "menus", removed...), s.deleteMenu)
	huma.Register(api, operation("publish-menu", http.MethodPost, "/v1/menus/{id}/publish",
		"Publish a menu to the screens showing it", "menus", changed...), s.publishMenuOp)
	huma.Register(api, operation("import-menu-csv", http.MethodPost, "/v1/menus/{id}/import-csv",
		"Import draft sections and products from a CSV file (does not publish)", "menus",
		append(changed, withErrors(http.StatusUnprocessableEntity))...), s.importMenuCSV)

	huma.Register(api, operation("get-shopify", http.MethodGet, "/v1/catalog/shopify", "The Shopify connection, without its token", "menus"), s.getShopify)
	huma.Register(api, operation("put-shopify", http.MethodPut, "/v1/catalog/shopify", "Store a Shopify shop and token", "menus", changed...), s.putShopify)
	huma.Register(api, operation("sync-shopify", http.MethodPost, "/v1/catalog/shopify/sync", "Pull products from Shopify", "menus",
		withErrors(http.StatusBadRequest, http.StatusNotFound, http.StatusBadGateway)), s.syncShopify)

	// Widgets
	huma.Register(api, operation("list-widgets", http.MethodGet, "/v1/widgets", "List widgets", "widgets"), s.listWidgets)
	huma.Register(api, operation("create-widget", http.MethodPost, "/v1/widgets", "Create a widget", "widgets", created...), s.createWidget)
	huma.Register(api, operation("get-widget", http.MethodGet, "/v1/widgets/{id}", "Get a widget", "widgets", fetched...), s.getWidget)
	huma.Register(api, operation("update-widget", http.MethodPatch, "/v1/widgets/{id}", "Change a widget", "widgets", changed...), s.updateWidget)
	huma.Register(api, operation("delete-widget", http.MethodDelete, "/v1/widgets/{id}", "Delete a widget no layout shows", "widgets", removed...), s.deleteWidget)

	// Groups and schedules
	huma.Register(api, operation("list-groups", http.MethodGet, "/v1/groups", "List groups", "groups"), s.listGroups)
	huma.Register(api, operation("create-group", http.MethodPost, "/v1/groups", "Create a group of screens", "groups", created...), s.createGroup)
	huma.Register(api, operation("update-group", http.MethodPatch, "/v1/groups/{id}", "Rename a group or change its screens", "groups", changed...), s.updateGroup)
	huma.Register(api, operation("delete-group", http.MethodDelete, "/v1/groups/{id}", "Delete a group (its screens stay)", "groups", removed...), s.deleteGroup)

	huma.Register(api, operation("list-schedules", http.MethodGet, "/v1/schedules", "List schedules", "schedules"), s.listSchedules)
	huma.Register(api, operation("create-schedule", http.MethodPost, "/v1/schedules", "Create a schedule", "schedules", created...), s.createSchedule)
	huma.Register(api, operation("update-schedule", http.MethodPatch, "/v1/schedules/{id}", "Change a schedule", "schedules", changed...), s.updateSchedule)
	huma.Register(api, operation("delete-schedule", http.MethodDelete, "/v1/schedules/{id}", "Delete a schedule", "schedules", removed...), s.deleteSchedule)

	// Approvals
	huma.Register(api, operation("list-approvals", http.MethodGet, "/v1/approvals", "List approvals", "approvals"), s.listApprovals)
	huma.Register(api, operation("create-approval", http.MethodPost, "/v1/approvals",
		"Ask for a playlist or layout to be published, as it is now", "approvals",
		append([]opOption{withErrors(http.StatusConflict)}, created...)...), s.createApproval)
	for _, d := range []struct{ verb, status, summary string }{
		{"approve", "approved", "Approve a request (publishes the version asked for)"},
		{"reject", "rejected", "Reject a request, or withdraw one's own"},
	} {
		huma.Register(api, operation(d.verb+"-approval", http.MethodPost, "/v1/approvals/{id}/"+d.verb,
			d.summary, "approvals", withErrors(http.StatusNotFound, http.StatusConflict)),
			func(ctx context.Context, in *struct {
				ID   string `path:"id" maxLength:"128"`
				Body *Decision
			},
			) (*bodyOut[Approval], error) {
				note := ""
				if in.Body != nil {
					note = in.Body.Note
				}
				return s.decideApproval(ctx, in.ID, d.status, note)
			})
	}

	// Labs: walls and mesh
	huma.Register(api, operation("list-walls", http.MethodGet, "/v1/walls", "List video walls", "walls"), s.listWalls)
	huma.Register(api, operation("create-wall", http.MethodPost, "/v1/walls", "Create a video wall", "walls", created...), s.createWall)
	huma.Register(api, operation("get-wall", http.MethodGet, "/v1/walls/{id}", "Get a video wall", "walls", fetched...), s.getWall)
	huma.Register(api, operation("update-wall", http.MethodPatch, "/v1/walls/{id}", "Change a video wall", "walls", changed...), s.updateWall)
	huma.Register(api, operation("delete-wall", http.MethodDelete, "/v1/walls/{id}", "Delete a video wall", "walls", removed...), s.deleteWall)

	huma.Register(api, operation("list-mesh-servers", http.MethodGet, "/v1/mesh/servers", "List mesh servers", "mesh"), s.listMesh)
	huma.Register(api, operation("create-mesh-server", http.MethodPost, "/v1/mesh/servers", "Register a mesh server", "mesh", created...), s.createMesh)
	huma.Register(api, operation("delete-mesh-server", http.MethodDelete, "/v1/mesh/servers/{id}", "Remove a mesh server", "mesh", removed...), s.deleteMesh)
	huma.Register(api, operation("set-mesh-consent", http.MethodPost, "/v1/mesh/servers/{id}/consent",
		"Grant or revoke a server's consent", "mesh", withErrors(http.StatusNotFound)),
		func(ctx context.Context, in *struct {
			ID   string `path:"id" maxLength:"128"`
			Body ConsentRequest
		},
		) (*bodyOut[MeshServer], error) {
			return s.setMeshConsent(ctx, in.ID, in.Body.Grant)
		})

	// Activity
	huma.Register(api, operation("list-activity", http.MethodGet, "/v1/activity", "Content changes, newest first", "activity"), s.listActivity)
}
