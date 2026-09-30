package csv_test

import (
	"strings"
	"testing"

	menucsv "github.com/nexiq/signage/cloud/internal/menus/csv"
)

func TestParseValidMenu(t *testing.T) {
	text := menucsv.Template() + "Mains,Classic Burger,Beef,14.50,burger.jpg,,yes\n"
	p := menucsv.Parse(text, "LKR", []menucsv.MediaRef{
		{ID: "med_1", Kind: "image", Name: "burger.jpg"},
	})
	if !p.OK {
		t.Fatalf("expected ok: %+v", p.Errors)
	}
	if p.ValidRows != 2 || p.Sections != 2 {
		t.Fatalf("rows/sections: %+v", p)
	}
}

func TestParseRejectsMissingColumns(t *testing.T) {
	p := menucsv.Parse("Name,Price\nBurger,10\n", "GBP", nil)
	if p.OK || len(p.Errors) == 0 {
		t.Fatalf("expected validation error: %+v", p)
	}
}

func TestParseDuplicateInCategory(t *testing.T) {
	text := "Category,Item Name,Price\nFood,Burger,10\nFood,Burger,11\n"
	p := menucsv.Parse(text, "GBP", nil)
	if p.OK {
		t.Fatal("expected duplicate error")
	}
}

func TestParseSoldOut(t *testing.T) {
	text := "Category,Item Name,Price,Available\nFood,Burger,10,no\n"
	p := menucsv.Parse(text, "GBP", nil)
	if !p.OK || !p.Rows[0].SoldOut {
		t.Fatalf("sold out: %+v", p.Rows)
	}
}

func TestParseMissingMedia(t *testing.T) {
	text := "Category,Item Name,Price,Image\nFood,Burger,10,missing.png\n"
	p := menucsv.Parse(text, "GBP", nil)
	if p.OK {
		t.Fatal("expected media error")
	}
	if !strings.Contains(p.Errors[0].Message, "media library") {
		t.Fatalf("message: %s", p.Errors[0].Message)
	}
}
