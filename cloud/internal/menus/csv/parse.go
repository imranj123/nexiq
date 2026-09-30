package csv

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
)

type RowError struct {
	Row     int    `json:"row"`
	Message string `json:"message"`
}

type ProductRow struct {
	Row         int
	Category    string
	Name        string
	Description string
	PriceCents  int64
	Currency    string
	SoldOut     bool
	ImageRef    string
	VideoRef    string
}

type Preview struct {
	OK           bool
	Sections     int
	ValidRows    int
	InvalidRows  int
	Rows         []ProductRow
	Errors       []RowError
	SectionOrder []string
	SectionItems map[string][]ProductRow
}

type MediaRef struct {
	ID   string
	Kind string
	Name string
}

func MediaIndex(refs []MediaRef) map[string][]MediaRef {
	out := map[string][]MediaRef{}
	for _, m := range refs {
		base := strings.ToLower(strings.TrimSpace(filepath.Base(m.Name)))
		full := strings.ToLower(strings.TrimSpace(m.Name))
		if base != "" {
			out[base] = append(out[base], m)
		}
		if full != "" && full != base {
			out[full] = append(out[full], m)
		}
	}
	return out
}

const template = "\ufeffCategory,Item Name,Description,Price,Image,Video,Available\n" +
	"Starters,Soup of the Day,Chef soup,6.50,, ,yes\n"

func Template() string { return template }

func Parse(text, defaultCurrency string, media []MediaRef) Preview {
	cur := strings.ToUpper(strings.TrimSpace(defaultCurrency))
	if cur == "" {
		cur = "GBP"
	}
	idx := MediaIndex(media)
	table := parseRecords(text)
	if len(table) == 0 {
		return Preview{Errors: []RowError{{Row: 1, Message: "CSV is empty or malformed"}}}
	}
	headers := table[0]
	catI := headerIndex(headers, "category", "categories", "section")
	nameI := headerIndex(headers, "itemname", "name", "item", "dish", "title")
	descI := headerIndex(headers, "description", "desc", "details")
	priceI := headerIndex(headers, "price", "cost", "amount")
	imageI := headerIndex(headers, "image", "imagefile", "photo")
	videoI := headerIndex(headers, "video", "videofile")
	availI := headerIndex(headers, "available", "availability", "instock")
	if catI < 0 || nameI < 0 || priceI < 0 {
		return Preview{
			InvalidRows: max(0, len(table)-1),
			Errors:      []RowError{{Row: 1, Message: "CSV must include Category, Item Name, and Price columns"}},
		}
	}
	var errors []RowError
	seen := map[string]bool{}
	sectionOrder := []string{}
	sectionItems := map[string][]ProductRow{}
	var rows []ProductRow
	valid, invalid := 0, 0
	for idxRow, cols := range table[1:] {
		line := idxRow + 2
		if !anyNonEmpty(cols) {
			invalid++
			errors = append(errors, RowError{Row: line, Message: "Empty or malformed row"})
			continue
		}
		category := strings.TrimSpace(cols[catI])
		name := strings.TrimSpace(cols[nameI])
		var desc string
		if descI >= 0 && descI < len(cols) {
			desc = strings.TrimSpace(cols[descI])
		}
		var rowErrs []string
		if category == "" {
			rowErrs = append(rowErrs, "Category is required")
		}
		if name == "" {
			rowErrs = append(rowErrs, "Item name is required")
		}
		cents, ok := parsePriceCents(cols[priceI])
		if !ok {
			rowErrs = append(rowErrs, "Price must be a non-negative number")
		}
		soldOut, ok := parseAvailable(availCol(cols, availI))
		if !ok {
			rowErrs = append(rowErrs, "Available must be yes or no")
		}
		var imageRef, videoRef string
		if imageI >= 0 && imageI < len(cols) {
			ref := strings.TrimSpace(cols[imageI])
			if ref != "" {
				if msg := resolveMedia(ref, "image", idx); msg != "" {
					rowErrs = append(rowErrs, msg)
				} else {
					imageRef = ref
				}
			}
		}
		if videoI >= 0 && videoI < len(cols) {
			ref := strings.TrimSpace(cols[videoI])
			if ref != "" {
				if msg := resolveMedia(ref, "video", idx); msg != "" {
					rowErrs = append(rowErrs, msg)
				} else {
					videoRef = ref
				}
			}
		}
		key := strings.ToLower(category) + "::" + strings.ToLower(name)
		if category != "" && name != "" && seen[key] {
			rowErrs = append(rowErrs, fmt.Sprintf("Duplicate item %q in category %q", name, category))
		}
		if len(rowErrs) > 0 {
			invalid++
			for _, m := range rowErrs {
				errors = append(errors, RowError{Row: line, Message: m})
			}
			continue
		}
		seen[key] = true
		valid++
		pr := ProductRow{
			Row: line, Category: category, Name: name, Description: desc,
			PriceCents: cents, Currency: cur, SoldOut: soldOut,
			ImageRef: imageRef, VideoRef: videoRef,
		}
		rows = append(rows, pr)
		if _, ok := sectionItems[category]; !ok {
			sectionOrder = append(sectionOrder, category)
			sectionItems[category] = []ProductRow{}
		}
		sectionItems[category] = append(sectionItems[category], pr)
	}
	return Preview{
		OK: len(errors) == 0 && valid > 0, Sections: len(sectionOrder),
		ValidRows: valid, InvalidRows: invalid, Rows: rows, Errors: errors,
		SectionOrder: sectionOrder, SectionItems: sectionItems,
	}
}

func resolveMedia(ref, kind string, idx map[string][]MediaRef) string {
	key := strings.ToLower(strings.TrimSpace(filepath.Base(ref)))
	if key == "" {
		key = strings.ToLower(strings.TrimSpace(ref))
	}
	hits := idx[key]
	var matched []MediaRef
	for _, h := range hits {
		if h.Kind != "" && h.Kind != kind {
			continue
		}
		matched = append(matched, h)
	}
	if len(matched) == 1 {
		return ""
	}
	if len(matched) > 1 {
		return fmt.Sprintf("%q matches multiple %s assets in the library", ref, kind)
	}
	if strings.TrimSpace(ref) == "" {
		return ""
	}
	return fmt.Sprintf("%s %q was not found in the media library — upload it first or use the asset name", kind, ref)
}

func ResolveMediaID(ref, kind string, idx map[string][]MediaRef) *string {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return nil
	}
	key := strings.ToLower(filepath.Base(ref))
	hits := idx[key]
	for _, h := range hits {
		if h.Kind == kind {
			id := h.ID
			return &id
		}
	}
	return nil
}

func availCol(cols []string, availI int) string {
	if availI < 0 || availI >= len(cols) {
		return "yes"
	}
	return cols[availI]
}

func anyNonEmpty(cols []string) bool {
	for _, c := range cols {
		if strings.TrimSpace(c) != "" {
			return true
		}
	}
	return false
}

func headerIndex(headers []string, aliases ...string) int {
	norm := make([]string, len(headers))
	for i, h := range headers {
		norm[i] = strings.ToLower(strings.ReplaceAll(strings.ReplaceAll(strings.TrimSpace(h), " ", ""), "_", ""))
	}
	for _, alias := range aliases {
		a := strings.ToLower(strings.ReplaceAll(alias, "_", ""))
		for i, h := range norm {
			if h == a {
				return i
			}
		}
	}
	return -1
}

func parseRecords(text string) [][]string {
	s := strings.TrimPrefix(text, "\ufeff")
	var rows [][]string
	var row []string
	var cell strings.Builder
	inQuotes := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if inQuotes {
			if c == '"' {
				if i+1 < len(s) && s[i+1] == '"' {
					cell.WriteByte('"')
					i++
				} else {
					inQuotes = false
				}
			} else {
				cell.WriteRune(rune(c))
			}
			continue
		}
		switch c {
		case '"':
			inQuotes = true
		case ',', '\t', ';':
			row = append(row, strings.TrimSpace(cell.String()))
			cell.Reset()
		case '\n':
			row = append(row, strings.TrimSpace(cell.String()))
			if len(row) > 1 || row[0] != "" {
				rows = append(rows, row)
			}
			row = nil
			cell.Reset()
		case '\r':
		default:
			cell.WriteRune(rune(c))
		}
	}
	row = append(row, strings.TrimSpace(cell.String()))
	if len(row) > 1 || (len(row) == 1 && row[0] != "") {
		rows = append(rows, row)
	}
	return rows
}

func parsePriceCents(raw string) (int64, bool) {
	text := strings.TrimSpace(raw)
	if text == "" || !strings.ContainsAny(text, "0123456789") {
		return 0, false
	}
	cleaned := strings.Map(func(r rune) rune {
		if (r >= '0' && r <= '9') || r == '.' || r == '-' {
			return r
		}
		return -1
	}, text)
	f, err := strconv.ParseFloat(cleaned, 64)
	if err != nil || f < 0 {
		return 0, false
	}
	return int64(f*100 + 0.5), true
}

func parseAvailable(raw string) (soldOut bool, ok bool) {
	v := strings.ToLower(strings.TrimSpace(raw))
	if v == "" {
		return false, true
	}
	switch v {
	case "yes", "true", "1", "y", "available", "instock", "in stock":
		return false, true
	case "no", "false", "0", "n", "unavailable", "soldout", "sold out", "out":
		return true, true
	default:
		return false, false
	}
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}
