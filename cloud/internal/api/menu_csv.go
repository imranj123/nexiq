package api

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/nexiq/signage/cloud/internal/ids"
	menucsv "github.com/nexiq/signage/cloud/internal/menus/csv"
	"github.com/nexiq/signage/cloud/internal/store"
	"github.com/nexiq/signage/cloud/internal/store/contentdb"
)

type menuCSVIn struct {
	ID string `path:"id" maxLength:"128"`
	IfMatch
	Body MenuCSVImport
}

func (s *server) importMenuCSV(ctx context.Context, in *menuCSVIn) (*bodyOut[MenuCSVImportResult], error) {
	org := orgID(ctx)
	mediaRefs, err := s.allMediaRefs(ctx, org)
	if err != nil {
		return nil, err
	}
	preview := menucsv.Parse(in.Body.CSV, in.Body.Currency, mediaRefs)
	result := previewToResult(preview, in.Body.DryRun)
	if !preview.OK {
		return &bodyOut[MenuCSVImportResult]{Body: result}, nil
	}
	if in.Body.DryRun {
		return &bodyOut[MenuCSVImportResult]{Body: result}, nil
	}
	var out Menu
	err = s.contentTx(ctx, func(tx *store.Store, q *contentdb.Queries) error {
		cur, err := q.LockMenu(ctx, contentdb.LockMenuParams{OrgID: org, ID: in.ID})
		if err != nil {
			return found(err, "The menu")
		}
		if err := in.check(cur.Version); err != nil {
			return err
		}
		products, err := s.allProducts(ctx, q, org)
		if err != nil {
			return err
		}
		byName, ambig := productNameIndex(products)
		unique := map[string]menucsv.ProductRow{}
		for _, row := range preview.Rows {
			key := strings.ToLower(strings.TrimSpace(row.Name))
			if ambig[key] {
				return problem(http.StatusUnprocessableEntity, CodeValidation, "More than one product is named "+row.Name+". Rename duplicates before importing.")
			}
			if _, ok := unique[key]; !ok {
				unique[key] = row
			}
		}
		idx := menucsv.MediaIndex(mediaRefs)
		created, updated := 0, 0
		productOfName := map[string]string{}
		for key, row := range unique {
			mediaID := menucsv.ResolveMediaID(row.ImageRef, "image", idx)
			motionID := menucsv.ResolveMediaID(row.VideoRef, "video", idx)
			if id, ok := byName[key]; ok {
				productOfName[key] = id
				p, err := q.LockProduct(ctx, contentdb.LockProductParams{OrgID: org, ID: id})
				if err != nil {
					return err
				}
				mediaPatch := Nullable[string]{}
				if mediaID != nil {
					mediaPatch = Nullable[string]{Set: true, Value: *mediaID}
				} else if row.ImageRef == "" {
					mediaPatch = Nullable[string]{Set: true, Null: true}
				}
				motionPatch := Nullable[string]{}
				if motionID != nil {
					motionPatch = Nullable[string]{Set: true, Value: *motionID}
				} else if row.VideoRef == "" {
					motionPatch = Nullable[string]{Set: true, Null: true}
				}
				params, err := applyProductPatch(p, ProductPatch{
					Description: &row.Description,
					PriceCents:  &row.PriceCents,
					Currency:    &row.Currency,
					SoldOut:     &row.SoldOut,
					MediaID:     mediaPatch,
					MotionID:    motionPatch,
				})
				if err != nil {
					return err
				}
				if _, err := q.UpdateProduct(ctx, params); err != nil {
					return err
				}
				updated++
				continue
			}
			p, err := q.InsertProduct(ctx, productParams(org, ids.New("prd"), row.Name, row.Description, row.Currency, "", row.PriceCents, nil, optIDPtr(mediaID), optIDPtr(motionID), row.SoldOut, nil, []string{}))
			if err != nil {
				return err
			}
			byName[key] = p.ID
			productOfName[key] = p.ID
			created++
		}
		for _, row := range preview.Rows {
			key := strings.ToLower(strings.TrimSpace(row.Name))
			productOfName[key] = byName[key]
		}
		var sections []MenuSection
		for _, secName := range preview.SectionOrder {
			items := preview.SectionItems[secName]
			var menuItems []MenuItem
			for _, row := range items {
				pid := productOfName[strings.ToLower(strings.TrimSpace(row.Name))]
				menuItems = append(menuItems, MenuItem{ProductID: pid})
			}
			sections = append(sections, MenuSection{Name: secName, Items: menuItems})
		}
		if err := writeSections(ctx, q, org, in.ID, sections); err != nil {
			return err
		}
		m, err := q.GetMenu(ctx, contentdb.GetMenuParams{OrgID: org, ID: in.ID})
		if err != nil {
			return err
		}
		by, err := sectionsOf(ctx, q, org, []string{m.ID})
		if err != nil {
			return err
		}
		out = toMenu(m, by[m.ID])
		result.Menu = &out
		result.ProductsCreated = created
		result.ProductsUpdated = updated
		result.OK = true
		return s.auditIn(ctx, tx, org, "menu.csv_import", "menu", m.ID, map[string]any{
			"sections": len(sections), "created": created, "updated": updated,
		})
	})
	if err != nil {
		return nil, err
	}
	return withETag(result, out.Version), nil
}

func previewToResult(p menucsv.Preview, dryRun bool) MenuCSVImportResult {
	errs := make([]MenuCSVRowError, len(p.Errors))
	for i, e := range p.Errors {
		errs[i] = MenuCSVRowError{Row: e.Row, Message: e.Message}
	}
	return MenuCSVImportResult{
		OK: p.OK, DryRun: dryRun, Sections: p.Sections,
		ValidRows: p.ValidRows, InvalidRows: p.InvalidRows, Errors: errs,
	}
}

func (s *server) allMediaRefs(ctx context.Context, org string) ([]menucsv.MediaRef, error) {
	var refs []menucsv.MediaRef
	err := s.content(ctx, func(q *contentdb.Queries) error {
		var afterAt *time.Time
		var afterID *string
		for {
			rows, err := q.ListMedia(ctx, contentdb.ListMediaParams{
				OrgID: org, AfterAt: afterAt, AfterID: afterID, Lim: 501,
			})
			if err != nil {
				return err
			}
			if len(rows) == 0 {
				return nil
			}
			for _, r := range rows {
				refs = append(refs, menucsv.MediaRef{ID: r.ID, Kind: r.Kind, Name: r.Name})
			}
			if len(rows) < 501 {
				return nil
			}
			last := rows[len(rows)-1]
			t := last.UpdatedAt
			id := last.ID
			afterAt, afterID = &t, &id
		}
	})
	return refs, err
}

func (s *server) allProducts(ctx context.Context, q *contentdb.Queries, org string) ([]*contentdb.Product, error) {
	var all []*contentdb.Product
	var afterAt *time.Time
	var afterID *string
	for {
		rows, err := q.ListProducts(ctx, contentdb.ListProductsParams{
			OrgID: org, AfterAt: afterAt, AfterID: afterID, Lim: 501,
		})
		if err != nil {
			return nil, err
		}
		if len(rows) == 0 {
			return all, nil
		}
		all = append(all, rows...)
		if len(rows) < 501 {
			return all, nil
		}
		last := rows[len(rows)-1]
		t := last.UpdatedAt
		id := last.ID
		afterAt, afterID = &t, &id
	}
}

func productNameIndex(products []*contentdb.Product) (byName map[string]string, ambiguous map[string]bool) {
	byName = map[string]string{}
	ambiguous = map[string]bool{}
	for _, p := range products {
		key := strings.ToLower(strings.TrimSpace(p.Name))
		if key == "" {
			continue
		}
		if _, ok := byName[key]; ok {
			ambiguous[key] = true
			continue
		}
		byName[key] = p.ID
	}
	return byName, ambiguous
}

func optIDPtr(id *string) string {
	if id == nil {
		return ""
	}
	return *id
}
