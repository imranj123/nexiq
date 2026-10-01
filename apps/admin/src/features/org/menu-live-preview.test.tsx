import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { MenuLivePreview } from "./menu-live-preview";
import type { Product } from "./queries";

const product: Product = {
  id: "prd_biryani",
  name: "Chicken Biryani",
  description: "Spiced rice",
  price_cents: 185_000,
  currency: "LKR",
  sold_out: false,
  version: 1,
} as Product;

describe("MenuLivePreview", () => {
  it("shows an empty state for a new menu with no demo burger rows", () => {
    render(
      <MenuLivePreview menuName="Test Restaurant Menu" sections={[]} products={[]} style={{}} />,
    );
    expect(screen.getByText("Your menu is empty")).toBeInTheDocument();
    expect(screen.queryByText(/Cheese Burger/i)).not.toBeInTheDocument();
    expect(screen.queryByText(/£12/)).not.toBeInTheDocument();
    expect(screen.queryByText(/^Lunch$/)).not.toBeInTheDocument();
  });

  it("renders real section and product prices in the product currency", () => {
    render(
      <MenuLivePreview
        menuName="Test Restaurant Menu"
        sections={[{ name: "Main courses", items: [{ product_id: product.id }] }]}
        products={[product]}
        style={{}}
      />,
    );
    expect(screen.getByText("Chicken Biryani")).toBeInTheDocument();
    expect(screen.getByText("Main courses")).toBeInTheDocument();
    const price = screen.getByText(/1[,.]?850/);
    expect(price.textContent).not.toContain("£12");
  });
});
