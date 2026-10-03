import { render, screen, within, fireEvent } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi, beforeEach } from "vitest";
import { MenuCardEditor } from "./menu-card-editor";
import { MENU_CARD_MIN_DEFAULT, readMenuCardMinPx } from "./menu-card-density";
import type { Product } from "./queries";

const burger: Product = {
  id: "p1",
  name: "Beef Burger",
  price_cents: 99000,
  currency: "LKR",
  sold_out: false,
  version: 1,
} as Product;

const chicken: Product = {
  id: "p2",
  name: "Chicken Burger",
  price_cents: 99000,
  currency: "LKR",
  sold_out: false,
  version: 1,
} as Product;

const pizza: Product = {
  id: "p3",
  name: "Margherita",
  price_cents: 110000,
  currency: "LKR",
  sold_out: false,
  version: 1,
} as Product;

const sections = [
  { name: "Burgers", items: [{ product_id: "p1" }, { product_id: "p2" }] },
  { name: "Pizzas", items: [{ product_id: "p3" }] },
];

describe("MenuCardEditor category tabs", () => {
  beforeEach(() => {
    try {
      localStorage.removeItem("nexiq.menu.editor.cardMinPx");
    } catch {
      // ignore
    }
  });

  it("renders horizontal category tabs including ALL", () => {
    render(
      <MenuCardEditor
        sections={sections}
        edit
        products={[burger, chicken, pizza]}
        onChange={() => {}}
        onEditProduct={() => {}}
        onAddNewItem={() => {}}
      />,
    );
    const tablist = screen.getByRole("tablist", { name: "Menu categories" });
    expect(within(tablist).getByRole("tab", { name: "All" })).toBeInTheDocument();
    expect(within(tablist).getByRole("tab", { name: "Burgers" })).toBeInTheDocument();
    expect(within(tablist).getByRole("tab", { name: "Pizzas" })).toBeInTheDocument();
  });

  it("shows all products when ALL is selected", () => {
    render(
      <MenuCardEditor
        sections={sections}
        edit={false}
        products={[burger, chicken, pizza]}
        onChange={() => {}}
        onEditProduct={() => {}}
        onAddNewItem={() => {}}
      />,
    );
    expect(screen.getByText("Beef Burger")).toBeInTheDocument();
    expect(screen.getByText("Chicken Burger")).toBeInTheDocument();
    expect(screen.getByText("Margherita")).toBeInTheDocument();
  });

  it("shows only Burgers products when Burgers tab is selected", async () => {
    const user = userEvent.setup();
    render(
      <MenuCardEditor
        sections={sections}
        edit={false}
        products={[burger, chicken, pizza]}
        onChange={() => {}}
        onEditProduct={() => {}}
        onAddNewItem={() => {}}
      />,
    );
    await user.click(screen.getByRole("tab", { name: "Burgers" }));
    expect(screen.getByText("Beef Burger")).toBeInTheDocument();
    expect(screen.getByText("Chicken Burger")).toBeInTheDocument();
    expect(screen.queryByText("Margherita")).not.toBeInTheDocument();
  });

  it("shows only Pizzas products when Pizzas tab is selected", async () => {
    const user = userEvent.setup();
    render(
      <MenuCardEditor
        sections={sections}
        edit={false}
        products={[burger, chicken, pizza]}
        onChange={() => {}}
        onEditProduct={() => {}}
        onAddNewItem={() => {}}
      />,
    );
    await user.click(screen.getByRole("tab", { name: "Pizzas" }));
    expect(screen.getByText("Margherita")).toBeInTheDocument();
    expect(screen.queryByText("Beef Burger")).not.toBeInTheDocument();
  });

  it("defaults card density smaller than large fixed columns", () => {
    expect(readMenuCardMinPx()).toBeGreaterThanOrEqual(180);
    expect(readMenuCardMinPx()).toBeLessThanOrEqual(MENU_CARD_MIN_DEFAULT + 20);
    render(
      <MenuCardEditor
        sections={sections}
        edit={false}
        products={[burger, chicken, pizza]}
        onChange={() => {}}
        onEditProduct={() => {}}
        onAddNewItem={() => {}}
      />,
    );
    const grid = screen.getByTestId("menu-card-grid");
    expect(grid.style.gridTemplateColumns).toMatch(/minmax\(200px/);
  });

  it("updates grid min width when card size slider moves", () => {
    render(
      <MenuCardEditor
        sections={sections}
        edit={false}
        products={[burger, chicken, pizza]}
        onChange={() => {}}
        onEditProduct={() => {}}
        onAddNewItem={() => {}}
      />,
    );
    const slider = screen.getByLabelText("Card size");
    fireEvent.change(slider, { target: { value: "320" } });
    const grid = screen.getByTestId("menu-card-grid");
    expect(grid.style.gridTemplateColumns).toMatch(/minmax\(320px/);
  });

  it("does not call onChange when only switching tabs", async () => {
    const user = userEvent.setup();
    const onChange = vi.fn();
    render(
      <MenuCardEditor
        sections={sections}
        edit
        products={[burger, chicken, pizza]}
        onChange={onChange}
        onEditProduct={() => {}}
        onAddNewItem={() => {}}
      />,
    );
    await user.click(screen.getByRole("tab", { name: "Pizzas" }));
    expect(onChange).not.toHaveBeenCalled();
  });

  it("calls onToggleSoldOut from the card switch", async () => {
    const user = userEvent.setup();
    const onToggleSoldOut = vi.fn();
    render(
      <MenuCardEditor
        sections={sections}
        edit
        products={[burger, chicken, pizza]}
        onChange={() => {}}
        onEditProduct={() => {}}
        onAddNewItem={() => {}}
        onToggleSoldOut={onToggleSoldOut}
      />,
    );
    const toggle = document.getElementById("sold-p1");
    expect(toggle).toBeTruthy();
    await user.click(toggle!);
    expect(onToggleSoldOut).toHaveBeenCalledWith(burger, true);
  });
});
