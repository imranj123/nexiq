import { fireEvent, screen } from "@testing-library/react";
import { useState } from "react";
import { describe, expect, it } from "vitest";
import { renderPage } from "@/test/render";
import type { BoardElement } from "./board-view";
import { EMPTY_CHROME } from "./chrome";
import { LayersPanel } from "./layers-panel";

function piece(id: string, extra: Partial<BoardElement> = {}): BoardElement {
  return {
    id,
    kind: "text",
    x: 10,
    y: 10,
    w: 20,
    h: 20,
    text: "Hello",
    size: 48,
    color: "",
    enter: "none",
    delay: 0,
    duration: 0,
    ease: "ease-out",
    photo: "",
    price: "",
    name_style: "",
    card: "",
    product_id: "",
    parts: [],
    category: "",
    page_size: 0,
    page_every: 0,
    page_enter: "",
    ...EMPTY_CHROME,
    align: "",
    shape: "",
    fit: "",
    source: "",
    media_id: "",
    ...extra,
  };
}

function Harness({ start }: { start: BoardElement[] }) {
  const [elements, setElements] = useState(start);
  const [selected, setSelected] = useState<string[]>([]);
  return (
    <LayersPanel
      elements={elements}
      products={[]}
      library={[]}
      selected={selected}
      cardId={null}
      partIds={[]}
      hoverId={null}
      disabled={false}
      onSelect={(id) => setSelected([id])}
      onSelectPart={() => {}}
      onOpenCard={() => {}}
      onHover={() => {}}
      onReorder={() => {}}
      onReorderParts={() => {}}
      onAddProduct={() => {}}
      onEditProduct={() => {}}
      onAddPicture={null}
      onPatch={(id, patch) =>
        setElements((cur) => cur.map((el) => (el.id === id ? { ...el, ...patch } : el)))
      }
      onPatchPart={() => {}}
    />
  );
}

describe("LayersPanel chrome", () => {
  it("hides and locks a layer from the list", () => {
    renderPage(<Harness start={[piece("a")]} />);
    fireEvent.click(screen.getByRole("button", { name: "Hide Hello" }));
    expect(screen.getByRole("button", { name: "Show Hello" })).toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: "Lock Hello" }));
    expect(screen.getByRole("button", { name: "Unlock Hello" })).toBeInTheDocument();
  });

  it("renames a layer on double-click", () => {
    renderPage(<Harness start={[piece("a")]} />);
    fireEvent.doubleClick(screen.getByRole("button", { name: "Hello" }));
    const field = screen.getByRole("textbox", { name: "Layer name" });
    fireEvent.change(field, { target: { value: "Hero" } });
    fireEvent.blur(field);
    expect(screen.getByRole("button", { name: "Hero" })).toBeInTheDocument();
  });
});
