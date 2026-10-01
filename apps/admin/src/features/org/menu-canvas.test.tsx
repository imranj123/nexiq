import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { MenuCanvas, type BoardElement } from "./menu-canvas";

const productsPiece: BoardElement = {
  id: "el_products",
  kind: "products",
  x: 8,
  y: 8,
  w: 80,
  h: 40,
  text: "",
  size: 28,
  color: "",
  enter: "fade",
  delay: 0,
};

describe("MenuCanvas", () => {
  it("does not show demo Cheese burger or £12 when no menu items exist", () => {
    render(
      <MenuCanvas
        elements={[productsPiece]}
        background="#121214"
        accent="#ffb020"
        ink="#ffffff"
        disabled
        selectedId={null}
        onSelect={() => {}}
        onChange={() => {}}
      />,
    );
    expect(screen.queryByText(/Cheese burger/i)).not.toBeInTheDocument();
    expect(screen.queryByText(/£12/)).not.toBeInTheDocument();
    expect(screen.getByText(/Your menu items appear here/i)).toBeInTheDocument();
  });

  it("shows real sample lines when provided", () => {
    render(
      <MenuCanvas
        elements={[productsPiece]}
        background="#121214"
        accent="#ffb020"
        ink="#ffffff"
        disabled
        selectedId={null}
        onSelect={() => {}}
        onChange={() => {}}
        sampleItems={[{ name: "Chicken Biryani", price: "LKR 1,850.00" }]}
      />,
    );
    expect(screen.getByText("Chicken Biryani")).toBeInTheDocument();
    expect(screen.getByText("LKR 1,850.00")).toBeInTheDocument();
  });
});
