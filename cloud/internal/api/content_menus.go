package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/nexiq/signage/cloud/internal/ids"
	"github.com/nexiq/signage/cloud/internal/store"
	"github.com/nexiq/signage/cloud/internal/store/contentdb"
)

// A published menu, as the manifest embeds it in a menu widget.
type menuSnapItem struct {
	ID             string   `json:"id"`
	ProductID      string   `json:"product_id"`
	Name           string   `json:"name"`
	Description    string   `json:"description,omitempty"`
	PriceCents     int64    `json:"price_cents"`
	Currency       string   `json:"currency"`
	CompareAtCents *int64   `json:"compare_at_cents,omitempty"`
	SoldOut        bool     `json:"sold_out"`
	Category       string   `json:"category,omitempty"`
	Calories       *int32   `json:"calories,omitempty"`
	Allergens      []string `json:"allergens,omitempty"`
	MediaID        string   `json:"media_id,omitempty"`
	MotionID       string   `json:"motion_id,omitempty"`
	Offer          *Offer   `json:"offer,omitempty"`
	Upsells        []struct {
		ProductID  string `json:"product_id"`
		Name       string `json:"name"`
		PriceCents int64  `json:"price_cents"`
	} `json:"upsells,omitempty"`
}

type menuSnapSection struct {
	ID    string         `json:"id"`
	Name  string         `json:"name"`
	Items []menuSnapItem `json:"items"`
}

type menuSnapshot struct {
	ID       string            `json:"id"`
	Name     string            `json:"name"`
	Style    MenuStyle         `json:"style"`
	Sections []menuSnapSection `json:"sections"`
}

func allergensOf(v []string) []string {
	if v == nil {
		return []string{}
	}
	return v
}

func toOffer(o *contentdb.Offer) *Offer {
	if o == nil {
		return nil
	}
	return &Offer{Label: o.Label, Kind: o.Kind, Amount: o.Amount}
}

func toProduct(p *contentdb.Product, offer *contentdb.Offer, upsells []string) Product {
	if upsells == nil {
		upsells = []string{}
	}
	return Product{
		ID: p.ID, Name: p.Name, Description: p.Description,
		PriceCents: p.PriceCents, Currency: p.Currency, CompareAtCents: p.CompareAtCents,
		MediaID: p.MediaID, MotionID: p.MotionID, SoldOut: p.SoldOut, Category: p.Category, Calories: p.Calories,
		Allergens: allergensOf(p.Allergens), Offer: toOffer(offer), UpsellIDs: upsells,
		ExternalSource: p.ExternalSource, Version: p.Version,
		CreatedAt: rfc3339(p.CreatedAt), UpdatedAt: rfc3339(p.UpdatedAt),
	}
}

func productExtras(ctx context.Context, q *contentdb.Queries, org string, ids []string) (map[string]*contentdb.Offer, map[string][]string, error) {
	offers := map[string]*contentdb.Offer{}
	upsells := map[string][]string{}
	if len(ids) == 0 {
		return offers, upsells, nil
	}
	rows, err := q.ListOffers(ctx, contentdb.ListOffersParams{OrgID: org, ProductIds: ids})
	if err != nil {
		return nil, nil, err
	}
	for _, o := range rows {
		offers[o.ProductID] = o
	}
	groups, err := q.ListUpsellGroups(ctx, contentdb.ListUpsellGroupsParams{OrgID: org, ProductIds: ids})
	if err != nil {
		return nil, nil, err
	}
	groupOf := map[string]string{}
	var groupIDs []string
	for _, g := range groups {
		groupOf[g.ID] = g.ProductID
		groupIDs = append(groupIDs, g.ID)
		upsells[g.ProductID] = []string{}
	}
	if len(groupIDs) > 0 {
		items, err := q.ListUpsellItems(ctx, contentdb.ListUpsellItemsParams{OrgID: org, GroupIds: groupIDs})
		if err != nil {
			return nil, nil, err
		}
		for _, it := range items {
			pid := groupOf[it.GroupID]
			upsells[pid] = append(upsells[pid], it.ProductID)
		}
	}
	return offers, upsells, nil
}

func (s *server) listProducts(ctx context.Context, in *PageParams) (*PageOutput[Product], error) {
	at, after, limit, err := timeCursor(*in)
	if err != nil {
		return nil, err
	}
	var out []Product
	var next *store.Cursor
	err = s.content(ctx, func(q *contentdb.Queries) error {
		rows, err := q.ListProducts(ctx, contentdb.ListProductsParams{
			OrgID: orgID(ctx), AfterAt: at, AfterID: after, Lim: int32(limit + 1), //nolint:gosec // G115: limit ≤ 500
		})
		if err != nil {
			return err
		}
		rows, next = pageRows(rows, limit, func(r *contentdb.Product) (time.Time, string) { return r.UpdatedAt, r.ID })
		ids := make([]string, len(rows))
		for i, r := range rows {
			ids[i] = r.ID
		}
		offers, upsells, err := productExtras(ctx, q, orgID(ctx), ids)
		if err != nil {
			return err
		}
		out = make([]Product, len(rows))
		for i, r := range rows {
			out[i] = toProduct(r, offers[r.ID], upsells[r.ID])
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return pageOf(out, next), nil
}

func (s *server) getProduct(ctx context.Context, in *idInput) (*bodyOut[Product], error) {
	var out Product
	err := s.content(ctx, func(q *contentdb.Queries) error {
		p, err := q.GetProduct(ctx, contentdb.GetProductParams{OrgID: orgID(ctx), ID: in.ID})
		if err != nil {
			return found(err, "The product")
		}
		offers, upsells, err := productExtras(ctx, q, orgID(ctx), []string{p.ID})
		if err != nil {
			return err
		}
		out = toProduct(p, offers[p.ID], upsells[p.ID])
		return nil
	})
	if err != nil {
		return nil, err
	}
	return withETag(out, out.Version), nil
}

func productParams(org, id, name, description, currency, category string, price int64, compare *int64, media, motion string, sold bool, calories *int32, allergens []string) contentdb.InsertProductParams {
	if currency == "" {
		currency = "GBP"
	}
	return contentdb.InsertProductParams{
		OrgID: org, ID: id, Name: strings.TrimSpace(name), Description: strings.TrimSpace(description),
		PriceCents: price, Currency: strings.ToUpper(currency), CompareAtCents: compare,
		MediaID: optID(media), MotionID: optID(motion), SoldOut: sold, Calories: calories,
		Allergens: allergensOf(allergens), Category: strings.TrimSpace(category),
	}
}

func (s *server) createProduct(ctx context.Context, in *createIn[ProductCreate]) (*bodyOut[Product], error) {
	var out Product
	b := in.Body
	category, err := cleanCategory(b.Category)
	if err != nil {
		return nil, err
	}
	err = s.contentTx(ctx, func(tx *store.Store, q *contentdb.Queries) error {
		p, err := q.InsertProduct(ctx, productParams(orgID(ctx), ids.New("prd"), b.Name, b.Description, b.Currency, category, b.PriceCents, b.CompareAtCents, b.MediaID, b.MotionID, b.SoldOut, b.Calories, b.Allergens))
		if err != nil {
			return err
		}
		out = toProduct(p, nil, nil)
		return s.auditIn(ctx, tx, orgID(ctx), "product.created", "product", p.ID, map[string]any{"name": p.Name})
	})
	if err != nil {
		return nil, err
	}
	return withETag(out, out.Version), nil
}

func applyProductPatch(cur *contentdb.Product, b ProductPatch) (contentdb.UpdateProductParams, error) {
	p := contentdb.UpdateProductParams{
		OrgID: cur.OrgID, ID: cur.ID, Name: cur.Name, Description: cur.Description,
		PriceCents: cur.PriceCents, Currency: cur.Currency, CompareAtCents: cur.CompareAtCents,
		MediaID: cur.MediaID, MotionID: cur.MotionID, SoldOut: cur.SoldOut, Category: cur.Category, Calories: cur.Calories,
		Allergens: allergensOf(cur.Allergens),
	}
	if b.Name != nil {
		p.Name = strings.TrimSpace(*b.Name)
	}
	if b.Description != nil {
		p.Description = strings.TrimSpace(*b.Description)
	}
	if b.PriceCents != nil {
		p.PriceCents = *b.PriceCents
	}
	if b.Currency != nil && *b.Currency != "" {
		p.Currency = strings.ToUpper(*b.Currency)
	}
	if b.CompareAtCents.Set {
		p.CompareAtCents = nil
		if !b.CompareAtCents.Null {
			p.CompareAtCents = &b.CompareAtCents.Value
		}
	}
	if b.MediaID.Set {
		p.MediaID = nil
		if !b.MediaID.Null {
			p.MediaID = optID(b.MediaID.Value)
		}
	}
	if b.MotionID.Set {
		p.MotionID = nil
		if !b.MotionID.Null {
			p.MotionID = optID(b.MotionID.Value)
		}
	}
	if b.SoldOut != nil {
		p.SoldOut = *b.SoldOut
	}
	if b.Category != nil {
		category, err := cleanCategory(*b.Category)
		if err != nil {
			return contentdb.UpdateProductParams{}, err
		}
		p.Category = category
	}
	if b.Calories.Set {
		p.Calories = nil
		if !b.Calories.Null {
			p.Calories = &b.Calories.Value
		}
	}
	if b.Allergens != nil {
		p.Allergens = allergensOf(*b.Allergens)
	}
	return p, nil
}

func (s *server) updateProduct(ctx context.Context, in *patchIn[ProductPatch]) (*bodyOut[Product], error) {
	var out Product
	err := s.contentTx(ctx, func(tx *store.Store, q *contentdb.Queries) error {
		cur, err := q.LockProduct(ctx, contentdb.LockProductParams{OrgID: orgID(ctx), ID: in.ID})
		if err != nil {
			return found(err, "The product")
		}
		if err := in.check(cur.Version); err != nil {
			return err
		}
		patch, err := applyProductPatch(cur, in.Body)
		if err != nil {
			return err
		}
		p, err := q.UpdateProduct(ctx, patch)
		if err != nil {
			return err
		}
		if err := republishProduct(ctx, q, orgID(ctx), p.ID); err != nil {
			return err
		}
		offers, upsells, err := productExtras(ctx, q, orgID(ctx), []string{p.ID})
		if err != nil {
			return err
		}
		out = toProduct(p, offers[p.ID], upsells[p.ID])
		return s.auditIn(ctx, tx, orgID(ctx), "product.updated", "product", p.ID, map[string]any{"name": p.Name})
	})
	if err != nil {
		return nil, err
	}
	s.push.PushOrg(ctx, orgID(ctx))
	return withETag(out, out.Version), nil
}

func (s *server) deleteProduct(ctx context.Context, in *idMatchInput) (*struct{}, error) {
	return nil, s.contentTx(ctx, func(tx *store.Store, q *contentdb.Queries) error {
		cur, err := q.LockProduct(ctx, contentdb.LockProductParams{OrgID: orgID(ctx), ID: in.ID})
		if err != nil {
			return found(err, "The product")
		}
		if err := in.check(cur.Version); err != nil {
			return err
		}
		if err := gone("The product")(q.DeleteProduct(ctx, contentdb.DeleteProductParams{OrgID: orgID(ctx), ID: in.ID})); err != nil {
			return err
		}
		return s.auditIn(ctx, tx, orgID(ctx), "product.deleted", "product", in.ID, map[string]any{"name": cur.Name})
	})
}

func validOffer(o Offer) error {
	if o.Kind == "percent" && (o.Amount < 1 || o.Amount > 100) {
		return problem(http.StatusBadRequest, CodeValidation, "A percent off is between 1 and 100.")
	}
	if o.Kind == "amount" && o.Amount < 1 {
		return problem(http.StatusBadRequest, CodeValidation, "An amount off has to be at least one minor unit.")
	}
	return nil
}

func (s *server) setOffer(ctx context.Context, in *struct {
	ID   string `path:"id" maxLength:"128"`
	Body Offer
},
) (*bodyOut[Product], error) {
	if err := validOffer(in.Body); err != nil {
		return nil, err
	}
	var out Product
	err := s.contentTx(ctx, func(tx *store.Store, q *contentdb.Queries) error {
		cur, err := q.LockProduct(ctx, contentdb.LockProductParams{OrgID: orgID(ctx), ID: in.ID})
		if err != nil {
			return found(err, "The product")
		}
		offer, err := q.UpsertOffer(ctx, contentdb.UpsertOfferParams{
			OrgID: orgID(ctx), ID: ids.New("ofr"), ProductID: cur.ID,
			Label: strings.TrimSpace(in.Body.Label), Kind: in.Body.Kind, Amount: in.Body.Amount,
		})
		if err != nil {
			return err
		}
		if err := republishProduct(ctx, q, orgID(ctx), cur.ID); err != nil {
			return err
		}
		_, upsells, err := productExtras(ctx, q, orgID(ctx), []string{cur.ID})
		if err != nil {
			return err
		}
		out = toProduct(cur, offer, upsells[cur.ID])
		return s.auditIn(ctx, tx, orgID(ctx), "product.offer", "product", cur.ID, map[string]any{"label": offer.Label})
	})
	if err != nil {
		return nil, err
	}
	s.push.PushOrg(ctx, orgID(ctx))
	return withETag(out, out.Version), nil
}

func (s *server) clearOffer(ctx context.Context, in *idInput) (*bodyOut[Product], error) {
	var out Product
	err := s.contentTx(ctx, func(tx *store.Store, q *contentdb.Queries) error {
		cur, err := q.LockProduct(ctx, contentdb.LockProductParams{OrgID: orgID(ctx), ID: in.ID})
		if err != nil {
			return found(err, "The product")
		}
		if err := q.DeleteOffer(ctx, contentdb.DeleteOfferParams{OrgID: orgID(ctx), ProductID: cur.ID}); err != nil {
			return err
		}
		if err := republishProduct(ctx, q, orgID(ctx), cur.ID); err != nil {
			return err
		}
		_, upsells, err := productExtras(ctx, q, orgID(ctx), []string{cur.ID})
		if err != nil {
			return err
		}
		out = toProduct(cur, nil, upsells[cur.ID])
		return s.auditIn(ctx, tx, orgID(ctx), "product.offer_cleared", "product", cur.ID, nil)
	})
	if err != nil {
		return nil, err
	}
	s.push.PushOrg(ctx, orgID(ctx))
	return withETag(out, out.Version), nil
}

func (s *server) setUpsell(ctx context.Context, in *struct {
	ID   string `path:"id" maxLength:"128"`
	Body struct {
		Name       string   `json:"name,omitempty" maxLength:"120"`
		ProductIDs []string `json:"product_ids" maxItems:"12"`
	}
},
) (*bodyOut[Product], error) {
	var out Product
	err := s.contentTx(ctx, func(tx *store.Store, q *contentdb.Queries) error {
		cur, err := q.LockProduct(ctx, contentdb.LockProductParams{OrgID: orgID(ctx), ID: in.ID})
		if err != nil {
			return found(err, "The product")
		}
		g, err := q.InsertUpsellGroup(ctx, contentdb.InsertUpsellGroupParams{
			OrgID: orgID(ctx), ID: ids.New("ups"), ProductID: cur.ID, Name: strings.TrimSpace(in.Body.Name),
		})
		if err != nil {
			return err
		}
		if err := q.DeleteUpsellItems(ctx, contentdb.DeleteUpsellItemsParams{OrgID: orgID(ctx), GroupID: g.ID}); err != nil {
			return err
		}
		if len(in.Body.ProductIDs) > 0 {
			pos := make([]int32, len(in.Body.ProductIDs))
			for i := range pos {
				pos[i] = int32(i) //nolint:gosec // G115: at most 12
			}
			if err := q.InsertUpsellItems(ctx, contentdb.InsertUpsellItemsParams{
				OrgID: orgID(ctx), GroupID: g.ID, ProductIds: in.Body.ProductIDs, Positions: pos,
			}); err != nil {
				return err
			}
		}
		if err := republishProduct(ctx, q, orgID(ctx), cur.ID); err != nil {
			return err
		}
		offers, upsells, err := productExtras(ctx, q, orgID(ctx), []string{cur.ID})
		if err != nil {
			return err
		}
		out = toProduct(cur, offers[cur.ID], upsells[cur.ID])
		return s.auditIn(ctx, tx, orgID(ctx), "product.upsell", "product", cur.ID, map[string]any{"count": len(in.Body.ProductIDs)})
	})
	if err != nil {
		return nil, err
	}
	s.push.PushOrg(ctx, orgID(ctx))
	return withETag(out, out.Version), nil
}

func sectionsOf(ctx context.Context, q *contentdb.Queries, org string, menuIDs []string) (map[string][]MenuSection, error) {
	out := map[string][]MenuSection{}
	if len(menuIDs) == 0 {
		return out, nil
	}
	sections, err := q.ListMenuSections(ctx, contentdb.ListMenuSectionsParams{OrgID: org, MenuIds: menuIDs})
	if err != nil {
		return nil, err
	}
	items, err := q.ListMenuItems(ctx, contentdb.ListMenuItemsParams{OrgID: org, MenuIds: menuIDs})
	if err != nil {
		return nil, err
	}
	var productIDs []string
	seen := map[string]bool{}
	for _, it := range items {
		if !seen[it.ProductID] {
			seen[it.ProductID] = true
			productIDs = append(productIDs, it.ProductID)
		}
	}
	products := map[string]*contentdb.Product{}
	if len(productIDs) > 0 {
		rows, err := q.ProductsByIDs(ctx, contentdb.ProductsByIDsParams{OrgID: org, Ids: productIDs})
		if err != nil {
			return nil, err
		}
		for _, p := range rows {
			products[p.ID] = p
		}
	}
	offers, _, err := productExtras(ctx, q, org, productIDs)
	if err != nil {
		return nil, err
	}
	bySection := map[string][]MenuItem{}
	for _, it := range items {
		item := MenuItem{ID: it.ID, ProductID: it.ProductID, Offer: toOffer(offers[it.ProductID])}
		if p := products[it.ProductID]; p != nil {
			item.Name, item.PriceCents, item.Currency, item.SoldOut = p.Name, p.PriceCents, p.Currency, p.SoldOut
		}
		bySection[it.SectionID] = append(bySection[it.SectionID], item)
	}
	for _, sec := range sections {
		items := bySection[sec.ID]
		if items == nil {
			items = []MenuItem{}
		}
		out[sec.MenuID] = append(out[sec.MenuID], MenuSection{ID: sec.ID, Name: sec.Name, Items: items})
	}
	return out, nil
}

func toMenu(m *contentdb.Menu, sections []MenuSection) Menu {
	if sections == nil {
		sections = []MenuSection{}
	}
	return Menu{
		ID: m.ID, Name: m.Name, Status: m.Status, Style: styleOf(m.Style), Sections: sections,
		HasUnpublishedChanges: m.PublishedVersion != nil && *m.PublishedVersion != m.Version,
		PublishedAt:           optTime(m.PublishedAt),
		Version:               m.Version, CreatedAt: rfc3339(m.CreatedAt), UpdatedAt: rfc3339(m.UpdatedAt),
	}
}

func styleOf(raw json.RawMessage) MenuStyle {
	var style MenuStyle
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &style)
	}
	if style.Preset == "" {
		style.Preset = "list"
	}
	return style
}

func cleanStyle(in MenuStyle) (json.RawMessage, error) {
	switch in.Preset {
	case "", "list", "deals", "columns", "cards":
	default:
		return nil, problem(http.StatusUnprocessableEntity, CodeValidation, "Choose list, deals, columns, or cards.")
	}
	if in.Preset == "" {
		in.Preset = "list"
	}
	for _, c := range []string{in.Background, in.Accent, in.Ink, in.Muted, in.CardColor} {
		if c != "" && !hexColor(c) {
			return nil, problem(http.StatusUnprocessableEntity, CodeValidation, "Colours are #RRGGBB.")
		}
	}
	if in.Columns != 0 && (in.Columns < 1 || in.Columns > 3) {
		return nil, problem(http.StatusUnprocessableEntity, CodeValidation, "A board has 1, 2, or 3 columns.")
	}
	if err := oneOf("photo", in.Photo, "", "left", "top", "circle", "wide", "none", "cutout"); err != nil {
		return nil, err
	}
	if err := oneOf("price", in.Price, "", "trailing", "chip", "banner", "below"); err != nil {
		return nil, err
	}
	if err := oneOf("name", in.NameStyle, "", "plain", "banner", "upper"); err != nil {
		return nil, err
	}
	if err := oneOf("card", in.Card, "", "plain", "filled", "outline"); err != nil {
		return nil, err
	}
	if err := oneOf("corners", in.Radius, "", "sharp", "soft", "round"); err != nil {
		return nil, err
	}
	if err := oneOf("spacing", in.Density, "", "compact", "regular", "roomy"); err != nil {
		return nil, err
	}
	if err := oneOf("section", in.Section, "", "text", "bar", "pill", "none"); err != nil {
		return nil, err
	}
	if err := oneOf("alignment", in.Align, "", "start", "center"); err != nil {
		return nil, err
	}
	if err := oneOf("weight", in.Weight, "", "regular", "medium", "bold"); err != nil {
		return nil, err
	}
	if in.Pad < 0 || in.Pad > 120 || in.Gap < 0 || in.Gap > 80 ||
		in.NameSize < 0 || in.NameSize > 96 || in.PriceSize < 0 || in.PriceSize > 96 ||
		in.BodySize < 0 || in.BodySize > 48 || in.Tracking < -4 || in.Tracking > 16 {
		return nil, problem(http.StatusUnprocessableEntity, CodeValidation, "A size is outside the range the board can draw.")
	}
	if len(in.Elements) > 24 {
		return nil, problem(http.StatusUnprocessableEntity, CodeValidation, "A board has at most 24 pieces.")
	}
	for i := range in.Elements {
		el := &in.Elements[i]
		if el.ID == "" || len(el.ID) > 40 {
			return nil, problem(http.StatusUnprocessableEntity, CodeValidation, "Each piece needs an id.")
		}
		if err := oneOf("piece", el.Kind, "text", "products", "product", "badge", "bar", "shape", "image", "line"); err != nil {
			return nil, err
		}
		if el.Kind == "product" && (el.ProductID == "" || len(el.ProductID) > 128) {
			return nil, problem(http.StatusUnprocessableEntity, CodeValidation, "A product card needs the product it shows.")
		}
		if el.X < 0 || el.X > 100 || el.Y < 0 || el.Y > 100 || el.W < 4 || el.W > 100 || el.H < 4 || el.H > 100 {
			return nil, problem(http.StatusUnprocessableEntity, CodeValidation, "A piece has to sit inside the board.")
		}
		if len(el.Text) > 120 || el.Size < 0 || el.Size > 120 || el.Delay < 0 || el.Delay > 4000 || el.Duration < 0 || el.Duration > 4000 {
			return nil, problem(http.StatusUnprocessableEntity, CodeValidation, "A piece's text or timing is out of range.")
		}
		if el.Color != "" && !hexColor(el.Color) {
			return nil, problem(http.StatusUnprocessableEntity, CodeValidation, "A piece colour is #RRGGBB.")
		}
		if err := oneOf("entrance", el.Enter, "", "none", "fade", "rise", "pop"); err != nil {
			return nil, err
		}
		if err := oneOf("easing", el.Ease, "", "linear", "ease", "ease-out"); err != nil {
			return nil, err
		}
		if err := oneOf("picture", el.Photo, "", "left", "top", "circle", "wide", "none", "inside", "cutout"); err != nil {
			return nil, err
		}
		if err := oneOf("price", el.Price, "", "trailing", "chip", "banner", "below"); err != nil {
			return nil, err
		}
		if err := oneOf("name", el.NameStyle, "", "plain", "banner", "upper"); err != nil {
			return nil, err
		}
		if err := oneOf("card", el.Card, "", "plain", "filled", "outline"); err != nil {
			return nil, err
		}
		if err := cleanChrome(el.Name, el.Rotation, el.Opacity, el.Radius, el.StrokeWidth, el.Stroke, el.Weight, el.Align); err != nil {
			return nil, err
		}
		shadow, err := cleanPaint(&el.FillTo, &el.FillAngle, el.Shadow)
		if err != nil {
			return nil, err
		}
		el.Shadow = shadow
		if err := cleanBoardArt(el); err != nil {
			return nil, err
		}
		if err := cleanParts(el); err != nil {
			return nil, err
		}
		if err := cleanPage(el); err != nil {
			return nil, err
		}
	}
	body, err := json.Marshal(in)
	if err != nil {
		return nil, err
	}
	return body, nil
}

func cleanCategory(s string) (string, error) {
	s = strings.TrimSpace(s)
	if len([]rune(s)) > 40 {
		return "", problem(http.StatusUnprocessableEntity, CodeValidation, "A category is at most 40 characters.")
	}
	return s, nil
}

func cleanPage(el *MenuElement) error {
	if el.Kind != "products" && (el.Category != "" || el.PageSize != 0 || el.PageEvery != 0 || el.PageEnter != "") {
		return problem(http.StatusUnprocessableEntity, CodeValidation, "Only a products list has a category or pages.")
	}
	category, err := cleanCategory(el.Category)
	if err != nil {
		return err
	}
	el.Category = category
	if el.PageSize < 0 || el.PageSize > 12 || el.PageEvery < 0 || el.PageEvery > 60 {
		return problem(http.StatusUnprocessableEntity, CodeValidation, "A page is 1 to 12 products, and turns every 0 to 60 seconds.")
	}
	return oneOf("turn", el.PageEnter, "", "none", "fade", "slide")
}

func cleanParts(el *MenuElement) error {
	if len(el.Parts) == 0 {
		return nil
	}
	if el.Kind != "product" && el.Kind != "products" {
		return problem(http.StatusUnprocessableEntity, CodeValidation, "Only a product card has layers inside it.")
	}
	if len(el.Parts) > 16 {
		return problem(http.StatusUnprocessableEntity, CodeValidation, "A card has at most 16 layers.")
	}
	for i := range el.Parts {
		part := &el.Parts[i]
		if part.ID == "" || len(part.ID) > 40 {
			return problem(http.StatusUnprocessableEntity, CodeValidation, "Each card layer needs an id.")
		}
		if err := oneOf("layer", part.Kind, "shape", "text", "image"); err != nil {
			return err
		}
		if part.X < 0 || part.X > 100 || part.Y < 0 || part.Y > 100 || part.W < 4 || part.W > 100 || part.H < 4 || part.H > 100 {
			return problem(http.StatusUnprocessableEntity, CodeValidation, "A card layer has to sit inside the card.")
		}
		if err := oneOf("shape", part.Shape, "", "rect", "round", "circle"); err != nil {
			return err
		}
		if err := oneOf("words", part.Field, "", "name", "price", "description", "text"); err != nil {
			return err
		}
		if len(part.Text) > 120 || part.Size < 0 || part.Size > 120 {
			return problem(http.StatusUnprocessableEntity, CodeValidation, "A card layer's text or size is out of range.")
		}
		if part.Color != "" && !hexColor(part.Color) {
			return problem(http.StatusUnprocessableEntity, CodeValidation, "A card layer colour is #RRGGBB.")
		}
		if err := oneOf("alignment", part.Align, "", "start", "center"); err != nil {
			return err
		}
		if err := oneOf("fit", part.Fit, "", "cover", "contain"); err != nil {
			return err
		}
		if err := oneOf("source", part.Source, "", "product", "media"); err != nil {
			return err
		}
		if len(part.MediaID) > 128 {
			return problem(http.StatusUnprocessableEntity, CodeValidation, "That picture is not in the library.")
		}
		if err := oneOf("fade", part.Fade, "", "top", "right", "bottom", "left"); err != nil {
			return err
		}
		if part.Angle < 0 || part.Angle > 360 {
			return problem(http.StatusUnprocessableEntity, CodeValidation, "A gradient angle is 0 to 360.")
		}
		if part.End != "" && !hexColor(part.End) {
			return problem(http.StatusUnprocessableEntity, CodeValidation, "A card layer colour is #RRGGBB.")
		}
		if err := cleanChrome(part.Name, part.Rotation, part.Opacity, part.Radius, part.StrokeWidth, part.Stroke, part.Weight, part.Align); err != nil {
			return err
		}
		shadow, err := cleanPaint(&part.FillTo, &part.FillAngle, part.Shadow)
		if err != nil {
			return err
		}
		part.Shadow = shadow
		if len(part.Points) > 8 {
			return problem(http.StatusUnprocessableEntity, CodeValidation, "A shape has at most 8 points.")
		}
		if len(part.Points) > 0 && len(part.Points) < 3 {
			return problem(http.StatusUnprocessableEntity, CodeValidation, "A free shape needs at least 3 points.")
		}
		for _, point := range part.Points {
			if point.X < 0 || point.X > 100 || point.Y < 0 || point.Y > 100 {
				return problem(http.StatusUnprocessableEntity, CodeValidation, "A point has to sit inside its shape.")
			}
		}
	}
	return nil
}

func cleanChrome(name string, rotation, opacity, radius, strokeWidth int32, stroke, weight, align string) error {
	if len(name) > 40 {
		return problem(http.StatusUnprocessableEntity, CodeValidation, "A layer name is at most 40 characters.")
	}
	if rotation < -180 || rotation > 180 {
		return problem(http.StatusUnprocessableEntity, CodeValidation, "Rotation is -180 to 180 degrees.")
	}
	if opacity < 0 || opacity > 100 {
		return problem(http.StatusUnprocessableEntity, CodeValidation, "Opacity is 0 to 100.")
	}
	if radius < 0 || radius > 200 {
		return problem(http.StatusUnprocessableEntity, CodeValidation, "A corner is 0 to 200 pixels.")
	}
	if strokeWidth < 0 || strokeWidth > 40 {
		return problem(http.StatusUnprocessableEntity, CodeValidation, "A stroke is 0 to 40 pixels.")
	}
	if stroke != "" && !hexColor(stroke) {
		return problem(http.StatusUnprocessableEntity, CodeValidation, "A stroke colour is #RRGGBB.")
	}
	if err := oneOf("weight", weight, "", "regular", "medium", "bold"); err != nil {
		return err
	}
	return oneOf("alignment", align, "", "start", "center")
}

func cleanPaint(fillTo *string, fillAngle *int32, shadow *LayerShadow) (*LayerShadow, error) {
	if *fillTo != "" && !hexColor(*fillTo) {
		return nil, problem(http.StatusUnprocessableEntity, CodeValidation, "A gradient colour is #RRGGBB.")
	}
	if *fillTo == "" {
		*fillAngle = 0
	}
	if *fillAngle < 0 || *fillAngle > 360 {
		return nil, problem(http.StatusUnprocessableEntity, CodeValidation, "A gradient angle is 0 to 360 degrees.")
	}
	if shadow == nil {
		return nil, nil
	}
	if shadow.X < -80 || shadow.X > 80 || shadow.Y < -80 || shadow.Y > 80 {
		return nil, problem(http.StatusUnprocessableEntity, CodeValidation, "A shadow offset is -80 to 80 pixels.")
	}
	if shadow.Blur < 0 || shadow.Blur > 24 {
		return nil, problem(http.StatusUnprocessableEntity, CodeValidation, "A shadow blur is 0 to 24 pixels.")
	}
	if shadow.Color == "" || !hexColor(shadow.Color) {
		return nil, problem(http.StatusUnprocessableEntity, CodeValidation, "A shadow colour is #RRGGBB.")
	}
	if shadow.X == 0 && shadow.Y == 0 && shadow.Blur == 0 {
		return nil, nil
	}
	return shadow, nil
}

func cleanBoardArt(el *MenuElement) error {
	if err := oneOf("shape", el.Shape, "", "rect", "round", "circle"); err != nil {
		return err
	}
	if err := oneOf("fit", el.Fit, "", "cover", "contain"); err != nil {
		return err
	}
	if err := oneOf("source", el.Source, "", "product", "media"); err != nil {
		return err
	}
	if len(el.MediaID) > 128 {
		return problem(http.StatusUnprocessableEntity, CodeValidation, "That picture is not in the library.")
	}
	if el.Kind != "image" && el.MediaID != "" {
		return problem(http.StatusUnprocessableEntity, CodeValidation, "Only a picture on the board has a library file.")
	}
	if el.Kind != "shape" && el.Kind != "image" && el.Shape != "" {
		return problem(http.StatusUnprocessableEntity, CodeValidation, "Only a shape or picture has an outline.")
	}
	return nil
}

func oneOf(name, value string, allowed ...string) error {
	for _, a := range allowed {
		if value == a {
			return nil
		}
	}
	return problem(http.StatusUnprocessableEntity, CodeValidation, "That "+name+" is not one of the choices.")
}

func hexColor(s string) bool {
	if (len(s) != 7 && len(s) != 9) || s[0] != '#' {
		return false
	}
	for _, c := range s[1:] {
		switch {
		case c >= '0' && c <= '9', c >= 'a' && c <= 'f', c >= 'A' && c <= 'F':
		default:
			return false
		}
	}
	return true
}

func writeSections(ctx context.Context, q *contentdb.Queries, org, menuID string, sections []MenuSection) error {
	if err := q.DeleteMenuSections(ctx, contentdb.DeleteMenuSectionsParams{OrgID: org, MenuID: menuID}); err != nil {
		return err
	}
	for i, sec := range sections {
		sid := sec.ID
		if sid == "" {
			sid = ids.New("sec")
		}
		if err := q.InsertMenuSection(ctx, contentdb.InsertMenuSectionParams{
			OrgID: org, MenuID: menuID, ID: sid, Name: strings.TrimSpace(sec.Name), Position: int32(i), //nolint:gosec // G115: at most 40
		}); err != nil {
			return err
		}
		for j, it := range sec.Items {
			iid := it.ID
			if iid == "" {
				iid = ids.New("itm")
			}
			if err := q.InsertMenuItem(ctx, contentdb.InsertMenuItemParams{
				OrgID: org, MenuID: menuID, SectionID: sid, ID: iid, ProductID: it.ProductID, Position: int32(j), //nolint:gosec // G115: at most 200
			}); err != nil {
				return err
			}
		}
	}
	return q.TouchMenu(ctx, contentdb.TouchMenuParams{OrgID: org, ID: menuID})
}

func (s *server) listMenus(ctx context.Context, in *PageParams) (*PageOutput[Menu], error) {
	at, after, limit, err := timeCursor(*in)
	if err != nil {
		return nil, err
	}
	var out []Menu
	var next *store.Cursor
	err = s.content(ctx, func(q *contentdb.Queries) error {
		rows, err := q.ListMenus(ctx, contentdb.ListMenusParams{
			OrgID: orgID(ctx), AfterAt: at, AfterID: after, Lim: int32(limit + 1), //nolint:gosec // G115: limit ≤ 500
		})
		if err != nil {
			return err
		}
		rows, next = pageRows(rows, limit, func(r *contentdb.Menu) (time.Time, string) { return r.UpdatedAt, r.ID })
		ids := make([]string, len(rows))
		for i, r := range rows {
			ids[i] = r.ID
		}
		by, err := sectionsOf(ctx, q, orgID(ctx), ids)
		if err != nil {
			return err
		}
		out = make([]Menu, len(rows))
		for i, r := range rows {
			out[i] = toMenu(r, by[r.ID])
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return pageOf(out, next), nil
}

func (s *server) getMenu(ctx context.Context, in *idInput) (*bodyOut[Menu], error) {
	var out Menu
	err := s.content(ctx, func(q *contentdb.Queries) error {
		m, err := q.GetMenu(ctx, contentdb.GetMenuParams{OrgID: orgID(ctx), ID: in.ID})
		if err != nil {
			return found(err, "The menu")
		}
		by, err := sectionsOf(ctx, q, orgID(ctx), []string{m.ID})
		if err != nil {
			return err
		}
		out = toMenu(m, by[m.ID])
		return nil
	})
	if err != nil {
		return nil, err
	}
	return withETag(out, out.Version), nil
}

func (s *server) createMenu(ctx context.Context, in *createIn[MenuCreate]) (*bodyOut[Menu], error) {
	var out Menu
	err := s.contentTx(ctx, func(tx *store.Store, q *contentdb.Queries) error {
		m, err := q.InsertMenu(ctx, contentdb.InsertMenuParams{OrgID: orgID(ctx), ID: ids.New("mnu"), Name: strings.TrimSpace(in.Body.Name)})
		if err != nil {
			return err
		}
		if len(in.Body.Sections) > 0 {
			if err := writeSections(ctx, q, orgID(ctx), m.ID, in.Body.Sections); err != nil {
				return err
			}
			m, err = q.GetMenu(ctx, contentdb.GetMenuParams{OrgID: orgID(ctx), ID: m.ID})
			if err != nil {
				return err
			}
		}
		by, err := sectionsOf(ctx, q, orgID(ctx), []string{m.ID})
		if err != nil {
			return err
		}
		out = toMenu(m, by[m.ID])
		return s.auditIn(ctx, tx, orgID(ctx), "menu.created", "menu", m.ID, map[string]any{"name": m.Name})
	})
	if err != nil {
		return nil, err
	}
	return withETag(out, out.Version), nil
}

func (s *server) updateMenu(ctx context.Context, in *patchIn[MenuPatch]) (*bodyOut[Menu], error) {
	var out Menu
	err := s.contentTx(ctx, func(tx *store.Store, q *contentdb.Queries) error {
		cur, err := q.LockMenu(ctx, contentdb.LockMenuParams{OrgID: orgID(ctx), ID: in.ID})
		if err != nil {
			return found(err, "The menu")
		}
		if err := in.check(cur.Version); err != nil {
			return err
		}
		m := cur
		if in.Body.Name != nil {
			m, err = q.UpdateMenuName(ctx, contentdb.UpdateMenuNameParams{OrgID: orgID(ctx), ID: in.ID, Name: strings.TrimSpace(*in.Body.Name)})
			if err != nil {
				return err
			}
		}
		if in.Body.Style != nil {
			raw, err := cleanStyle(*in.Body.Style)
			if err != nil {
				return err
			}
			m, err = q.UpdateMenuStyle(ctx, contentdb.UpdateMenuStyleParams{OrgID: orgID(ctx), ID: in.ID, Style: raw})
			if err != nil {
				return err
			}
		}
		if in.Body.Sections != nil {
			if err := writeSections(ctx, q, orgID(ctx), in.ID, *in.Body.Sections); err != nil {
				return err
			}
			m, err = q.GetMenu(ctx, contentdb.GetMenuParams{OrgID: orgID(ctx), ID: in.ID})
			if err != nil {
				return err
			}
		}
		by, err := sectionsOf(ctx, q, orgID(ctx), []string{m.ID})
		if err != nil {
			return err
		}
		out = toMenu(m, by[m.ID])
		return s.auditIn(ctx, tx, orgID(ctx), "menu.updated", "menu", m.ID, map[string]any{"name": m.Name})
	})
	if err != nil {
		return nil, err
	}
	return withETag(out, out.Version), nil
}

func publishMenu(ctx context.Context, q *contentdb.Queries, org string, cur *contentdb.Menu) (*contentdb.Menu, error) {
	by, err := sectionsOf(ctx, q, org, []string{cur.ID})
	if err != nil {
		return nil, err
	}
	var productIDs []string
	seen := map[string]bool{}
	for _, sec := range by[cur.ID] {
		for _, it := range sec.Items {
			if !seen[it.ProductID] {
				seen[it.ProductID] = true
				productIDs = append(productIDs, it.ProductID)
			}
		}
	}
	products := map[string]*contentdb.Product{}
	if len(productIDs) > 0 {
		rows, err := q.ProductsByIDs(ctx, contentdb.ProductsByIDsParams{OrgID: org, Ids: productIDs})
		if err != nil {
			return nil, err
		}
		for _, p := range rows {
			products[p.ID] = p
		}
	}
	offers, upsells, err := productExtras(ctx, q, org, productIDs)
	if err != nil {
		return nil, err
	}
	var extra []string
	for _, ids := range upsells {
		for _, id := range ids {
			if !seen[id] {
				seen[id] = true
				extra = append(extra, id)
			}
		}
	}
	if len(extra) > 0 {
		rows, err := q.ProductsByIDs(ctx, contentdb.ProductsByIDsParams{OrgID: org, Ids: extra})
		if err != nil {
			return nil, err
		}
		for _, p := range rows {
			products[p.ID] = p
		}
	}
	snap := menuSnapshot{ID: cur.ID, Name: cur.Name, Style: styleOf(cur.Style)}
	for _, sec := range by[cur.ID] {
		out := menuSnapSection{ID: sec.ID, Name: sec.Name}
		for _, it := range sec.Items {
			p := products[it.ProductID]
			if p == nil {
				continue
			}
			item := menuSnapItem{
				ID: it.ID, ProductID: p.ID, Name: p.Name, Description: p.Description,
				PriceCents: p.PriceCents, Currency: p.Currency, CompareAtCents: p.CompareAtCents,
				SoldOut: p.SoldOut, Category: p.Category, Calories: p.Calories, Allergens: allergensOf(p.Allergens),
				MediaID: deref(p.MediaID), MotionID: deref(p.MotionID), Offer: toOffer(offers[p.ID]),
			}
			for _, uid := range upsells[p.ID] {
				if u := products[uid]; u != nil {
					item.Upsells = append(item.Upsells, struct {
						ProductID  string `json:"product_id"`
						Name       string `json:"name"`
						PriceCents int64  `json:"price_cents"`
					}{ProductID: u.ID, Name: u.Name, PriceCents: u.PriceCents})
				}
			}
			out.Items = append(out.Items, item)
		}
		if out.Items == nil {
			out.Items = []menuSnapItem{}
		}
		snap.Sections = append(snap.Sections, out)
	}
	if snap.Sections == nil {
		snap.Sections = []menuSnapSection{}
	}
	body, err := json.Marshal(snap)
	if err != nil {
		return nil, err
	}
	return q.PublishMenu(ctx, contentdb.PublishMenuParams{OrgID: org, ID: cur.ID, Published: body})
}

// republishProduct copies the product's current price, sold-out state and
// offer into every published menu that shows it.
func republishProduct(ctx context.Context, q *contentdb.Queries, org, productID string) error {
	menus, err := q.PublishedMenusUsingProduct(ctx, contentdb.PublishedMenusUsingProductParams{OrgID: org, ProductID: productID})
	if err != nil {
		return err
	}
	for _, m := range menus {
		locked, err := q.LockMenu(ctx, contentdb.LockMenuParams{OrgID: org, ID: m.ID})
		if err != nil {
			return err
		}
		if _, err := publishMenu(ctx, q, org, locked); err != nil {
			return err
		}
	}
	return nil
}

func (s *server) publishMenuOp(ctx context.Context, in *idMatchInput) (*bodyOut[Menu], error) {
	var out Menu
	err := s.contentTx(ctx, func(tx *store.Store, q *contentdb.Queries) error {
		cur, err := q.LockMenu(ctx, contentdb.LockMenuParams{OrgID: orgID(ctx), ID: in.ID})
		if err != nil {
			return found(err, "The menu")
		}
		if err := in.check(cur.Version); err != nil {
			return err
		}
		m, err := publishMenu(ctx, q, orgID(ctx), cur)
		if err != nil {
			return err
		}
		by, err := sectionsOf(ctx, q, orgID(ctx), []string{m.ID})
		if err != nil {
			return err
		}
		out = toMenu(m, by[m.ID])
		return s.auditIn(ctx, tx, orgID(ctx), "menu.published", "menu", m.ID, map[string]any{"name": m.Name, "version": m.Version})
	})
	if err != nil {
		return nil, err
	}
	s.push.PushOrg(ctx, orgID(ctx))
	return withETag(out, out.Version), nil
}

func (s *server) deleteMenu(ctx context.Context, in *idMatchInput) (*struct{}, error) {
	return nil, s.contentTx(ctx, func(tx *store.Store, q *contentdb.Queries) error {
		cur, err := q.LockMenu(ctx, contentdb.LockMenuParams{OrgID: orgID(ctx), ID: in.ID})
		if err != nil {
			return found(err, "The menu")
		}
		if err := in.check(cur.Version); err != nil {
			return err
		}
		if err := gone("The menu")(q.DeleteMenu(ctx, contentdb.DeleteMenuParams{OrgID: orgID(ctx), ID: in.ID})); err != nil {
			return err
		}
		return s.auditIn(ctx, tx, orgID(ctx), "menu.deleted", "menu", in.ID, map[string]any{"name": cur.Name})
	})
}

func (s *server) getShopify(ctx context.Context, _ *struct{}) (*bodyOut[ShopifyConnection], error) {
	var out ShopifyConnection
	err := s.content(ctx, func(q *contentdb.Queries) error {
		row, err := q.GetCatalogSource(ctx, contentdb.GetCatalogSourceParams{OrgID: orgID(ctx), Kind: "shopify"})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		out.Connected = true
		out.Domain = row.Domain
		out.LastSyncAt = optTime(row.LastSyncAt)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &bodyOut[ShopifyConnection]{Body: out}, nil
}

func (s *server) putShopify(ctx context.Context, in *createIn[ShopifyConnect]) (*bodyOut[ShopifyConnection], error) {
	host, err := shopifyShop(in.Body.Domain)
	if err != nil {
		return nil, problem(http.StatusBadRequest, CodeValidation, "The shop has to be a myshopify.com address.")
	}
	var out ShopifyConnection
	err = s.contentTx(ctx, func(tx *store.Store, q *contentdb.Queries) error {
		row, err := q.UpsertCatalogSource(ctx, contentdb.UpsertCatalogSourceParams{
			OrgID: orgID(ctx), ID: ids.New("cat"), Kind: "shopify", Domain: host, Token: strings.TrimSpace(in.Body.Token),
		})
		if err != nil {
			return err
		}
		out = ShopifyConnection{Connected: true, Domain: row.Domain, LastSyncAt: optTime(row.LastSyncAt)}
		return s.auditIn(ctx, tx, orgID(ctx), "catalog.shopify", "catalog", row.ID, map[string]any{"domain": host})
	})
	if err != nil {
		return nil, err
	}
	return &bodyOut[ShopifyConnection]{Body: out}, nil
}

func (s *server) syncShopify(ctx context.Context, _ *struct{}) (*bodyOut[ShopifySync], error) {
	var domain, token string
	err := s.content(ctx, func(q *contentdb.Queries) error {
		row, err := q.GetCatalogSource(ctx, contentdb.GetCatalogSourceParams{OrgID: orgID(ctx), Kind: "shopify"})
		if err != nil {
			return found(err, "The Shopify connection")
		}
		domain, token = row.Domain, row.Token
		return nil
	})
	if err != nil {
		return nil, err
	}
	products, err := listShopifyProducts(ctx, domain, token)
	if err != nil {
		return nil, problem(http.StatusBadGateway, CodeBadRequest, "Shopify did not return the products.")
	}
	var created, updated int
	err = s.contentTx(ctx, func(tx *store.Store, q *contentdb.Queries) error {
		var touched []string
		for _, sp := range products {
			id, wasNew, err := s.upsertShopifyProduct(ctx, tx, q, orgID(ctx), sp)
			if err != nil {
				return err
			}
			if wasNew {
				created++
			} else {
				updated++
			}
			touched = append(touched, id)
		}
		for _, id := range touched {
			if err := republishProduct(ctx, q, orgID(ctx), id); err != nil {
				return err
			}
		}
		if err := q.TouchCatalogSource(ctx, contentdb.TouchCatalogSourceParams{OrgID: orgID(ctx), Kind: "shopify"}); err != nil {
			return err
		}
		return s.auditIn(ctx, tx, orgID(ctx), "catalog.shopify_sync", "catalog", domain, map[string]any{"created": created, "updated": updated})
	})
	if err != nil {
		return nil, err
	}
	s.push.PushOrg(ctx, orgID(ctx))
	return &bodyOut[ShopifySync]{Body: ShopifySync{Created: created, Updated: updated}}, nil
}

func (s *server) upsertShopifyProduct(ctx context.Context, tx *store.Store, q *contentdb.Queries, org string, sp shopProduct) (string, bool, error) {
	external := strconv.FormatInt(sp.ID, 10)
	price := int64(0)
	var compare *int64
	sold := false
	if len(sp.Variants) > 0 {
		v := sp.Variants[0]
		if cents, ok := moneyCents(v.Price); ok {
			price = cents
		}
		if cents, ok := moneyCents(v.CompareAtPrice); ok {
			compare = &cents
		}
		if v.InventoryManaged != "" && v.InventoryQty <= 0 {
			sold = true
		}
	}
	image := ""
	if len(sp.Images) > 0 {
		image = strings.TrimSpace(sp.Images[0].Src)
	}
	cur, err := q.ProductByExternal(ctx, contentdb.ProductByExternalParams{OrgID: org, ExternalSource: "shopify", ExternalID: external})
	if errors.Is(err, pgx.ErrNoRows) {
		p, err := q.InsertProduct(ctx, contentdb.InsertProductParams{
			OrgID: org, ID: ids.New("prd"), Name: strings.TrimSpace(sp.Title), Description: plainText(sp.BodyHTML),
			PriceCents: price, Currency: "GBP", CompareAtCents: compare, SoldOut: sold,
			Allergens: []string{}, ExternalSource: "shopify", ExternalID: external, MediaID: nil, Category: "",
		})
		if err != nil {
			return "", false, err
		}
		if err := s.attachShopifyImage(ctx, tx, q, org, p, sp.Title, image); err != nil {
			return "", false, err
		}
		return p.ID, true, nil
	}
	if err != nil {
		return "", false, err
	}
	updated, err := q.UpdateProduct(ctx, contentdb.UpdateProductParams{
		OrgID: org, ID: cur.ID, Name: strings.TrimSpace(sp.Title), Description: plainText(sp.BodyHTML),
		PriceCents: price, Currency: cur.Currency, CompareAtCents: compare, MediaID: cur.MediaID, MotionID: cur.MotionID,
		SoldOut: sold, Category: cur.Category, Calories: cur.Calories, Allergens: allergensOf(cur.Allergens),
	})
	if err != nil {
		return "", false, err
	}
	if updated.MediaID == nil {
		if err := s.attachShopifyImage(ctx, tx, q, org, updated, sp.Title, image); err != nil {
			return "", false, err
		}
	}
	return updated.ID, false, nil
}

func (s *server) attachShopifyImage(ctx context.Context, tx *store.Store, q *contentdb.Queries, org string, p *contentdb.Product, name, image string) error {
	if image == "" || (!strings.HasPrefix(image, "https://") && !strings.HasPrefix(image, "http://")) {
		return nil
	}
	m, err := q.InsertMedia(ctx, contentdb.InsertMediaParams{
		OrgID: org, ID: ids.New("med"), Name: strings.TrimSpace(name), Kind: "image",
		Url: image, Tags: []string{"shopify"}, Status: "importing",
	})
	if err != nil {
		return err
	}
	if _, err := q.UpdateProduct(ctx, contentdb.UpdateProductParams{
		OrgID: org, ID: p.ID, Name: p.Name, Description: p.Description,
		PriceCents: p.PriceCents, Currency: p.Currency, CompareAtCents: p.CompareAtCents,
		MediaID: &m.ID, MotionID: p.MotionID, SoldOut: p.SoldOut, Category: p.Category, Calories: p.Calories,
		Allergens: allergensOf(p.Allergens),
	}); err != nil {
		return err
	}
	return s.media.ImportMedia(ctx, tx, org, m.ID)
}
