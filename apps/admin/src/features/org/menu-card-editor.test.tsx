import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import { MenuCardEditor } from "./menu-card-editor";
import type { Product } from "./queries";

const product: Product = {
  id: "prd_biryani",
  name: "Chicken Biryani",
  price_cents: 185_000,
  currency: "LKR",
  sold_out: true,
  version: 1,
} as Product;

describe("MenuCardEditor", () => {
  it("renders product cards with currency and sold-out state", async () => {
    const user = userEvent.setup();
    const onChange = vi.fn();
    render(
      <MenuCardEditor
        sections={[{ name: "Main courses", items: [{ product_id: product.id }] }]}
        edit
        products={[product]}
        onChange={onChange}
        onEditProduct={() => {}}
        onAddNewItem={() => {}}
      />,
    );
    expect(screen.getByText("Chicken Biryani")).toBeInTheDocument();
    expect(screen.getByText(/1[,.]?850/)).toBeInTheDocument();
    expect(screen.getByText("Sold out")).toBeInTheDocument();
    await user.clear(screen.getByLabelText("Section name"));
    await user.type(screen.getByLabelText("Section name"), "Mains");
    expect(onChange).toHaveBeenCalled();
  });
});
