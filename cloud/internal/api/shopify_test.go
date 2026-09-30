package api

import "testing"

func TestShopifyShop(t *testing.T) {
	host, err := shopifyShop("HTTPS://Acme.myshopify.com/admin")
	if err != nil || host != "acme.myshopify.com" {
		t.Fatalf("host %q err %v", host, err)
	}
	for _, bad := range []string{"", "example.com", "acme.myshopify.com.evil.com", "http://127.0.0.1", "shop.example.com"} {
		if _, err := shopifyShop(bad); err == nil {
			t.Fatalf("accepted %q", bad)
		}
	}
}

func TestMoneyCents(t *testing.T) {
	cents, ok := moneyCents("12.5")
	if !ok || cents != 1250 {
		t.Fatalf("got %d %v", cents, ok)
	}
	if _, ok := moneyCents("-1.00"); ok {
		t.Fatal("accepted a negative price")
	}
	if _, ok := moneyCents(""); ok {
		t.Fatal("accepted an empty price")
	}
}

func TestShopifyNextStaysOnTheShop(t *testing.T) {
	link := `<https://acme.myshopify.com/admin/api/2024-10/products.json?page_info=abc>; rel="next"`
	if got := shopifyNext(link, "acme.myshopify.com"); got == "" {
		t.Fatal("dropped the next page")
	}
	if got := shopifyNext(`<https://evil.example/x>; rel="next"`, "acme.myshopify.com"); got != "" {
		t.Fatal("followed a link off the shop")
	}
}
