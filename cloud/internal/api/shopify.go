package api

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// A shop domain is the only host this import will call.
var shopifyDomain = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*\.myshopify\.com$`)

const shopifyAPI = "2024-10"

type shopProduct struct {
	ID       int64  `json:"id"`
	Title    string `json:"title"`
	BodyHTML string `json:"body_html"`
	Images   []struct {
		Src string `json:"src"`
	} `json:"images"`
	Variants []struct {
		Price            string `json:"price"`
		CompareAtPrice   string `json:"compare_at_price"`
		InventoryQty     int    `json:"inventory_quantity"`
		InventoryManaged string `json:"inventory_management"`
	} `json:"variants"`
}

type shopPage struct {
	Products []shopProduct `json:"products"`
}

// shopifyShop returns the host, or an error when it is not a Shopify shop.
func shopifyShop(domain string) (string, error) {
	host := strings.ToLower(strings.TrimSpace(domain))
	host = strings.TrimPrefix(host, "https://")
	host = strings.TrimPrefix(host, "http://")
	host = strings.TrimSuffix(host, "/")
	if i := strings.IndexByte(host, '/'); i >= 0 {
		host = host[:i]
	}
	if !shopifyDomain.MatchString(host) {
		return "", fmt.Errorf("shopify: domain")
	}
	return host, nil
}

// moneyCents reads a Shopify price ("12.50") as minor units.
func moneyCents(raw string) (int64, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, false
	}
	neg := strings.HasPrefix(s, "-")
	s = strings.TrimPrefix(s, "-")
	whole, frac, _ := strings.Cut(s, ".")
	if whole == "" {
		whole = "0"
	}
	w, err := strconv.ParseInt(whole, 10, 64)
	if err != nil {
		return 0, false
	}
	var f int64
	if frac != "" {
		if len(frac) > 2 {
			frac = frac[:2]
		}
		for len(frac) < 2 {
			frac += "0"
		}
		f, err = strconv.ParseInt(frac, 10, 64)
		if err != nil {
			return 0, false
		}
	}
	if neg {
		return 0, false
	}
	return w*100 + f, true
}

func plainText(html string) string {
	var b strings.Builder
	in := false
	for _, r := range html {
		switch {
		case r == '<':
			in = true
		case r == '>':
			in = false
		case !in:
			b.WriteRune(r)
		}
	}
	s := strings.Join(strings.Fields(b.String()), " ")
	if len(s) > 4000 {
		s = s[:4000]
	}
	return s
}

// listShopifyProducts pulls a shop's products. Redirects off the shop are
// refused, so the token is never sent anywhere else.
func listShopifyProducts(ctx context.Context, domain, token string) ([]shopProduct, error) {
	host, err := shopifyShop(domain)
	if err != nil {
		return nil, err
	}
	client := &http.Client{
		Timeout: 30 * time.Second,
		CheckRedirect: func(req *http.Request, _ []*http.Request) error {
			if req.URL.Host != host {
				return fmt.Errorf("shopify: redirect")
			}
			return nil
		},
	}
	next := "https://" + host + "/admin/api/" + shopifyAPI + "/products.json?limit=250"
	var all []shopProduct
	for page := 0; page < 8 && next != ""; page++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, next, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("X-Shopify-Access-Token", token)
		res, err := client.Do(req)
		if err != nil {
			return nil, err
		}
		body, _ := io.ReadAll(io.LimitReader(res.Body, 8<<20))
		res.Body.Close()
		if res.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("shopify: status %d", res.StatusCode)
		}
		var parsed shopPage
		if err := json.Unmarshal(body, &parsed); err != nil {
			return nil, err
		}
		all = append(all, parsed.Products...)
		next = shopifyNext(res.Header.Get("Link"), host)
	}
	return all, nil
}

// shopifyNext is the next page, and only when it stays on this shop.
func shopifyNext(link, host string) string {
	for _, part := range strings.Split(link, ",") {
		part = strings.TrimSpace(part)
		if !strings.Contains(part, `rel="next"`) {
			continue
		}
		start, end := strings.IndexByte(part, '<'), strings.IndexByte(part, '>')
		if start < 0 || end <= start {
			return ""
		}
		raw := part[start+1 : end]
		if !strings.HasPrefix(raw, "https://"+host+"/") {
			return ""
		}
		return raw
	}
	return ""
}
