import { act, fireEvent, screen } from "@testing-library/react";
import { useState } from "react";
import { describe, expect, it } from "vitest";
import { renderPage } from "@/test/render";
import type { BoardElement, BoardProduct, CardLook } from "./designer/board-view";
import { EMPTY_CHROME } from "./designer/chrome";
import { DesignWorkspace } from "./menu-design";

const look: CardLook = {
  photo: "left",
  price: "trailing",
  nameStyle: "plain",
  card: "plain",
  radius: 12,
  accent: "#f5a623",
  ink: "#ffffff",
  muted: "#ffffffb3",
  cardColor: "#121214",
  align: "start",
  photos: true,
  description: false,
  gap: 16,
  nameSize: 22,
  priceSize: 22,
  bodySize: 15,
  weight: 600,
  tracking: 0,
};

function piece(id: string, kind: BoardElement["kind"], extra: Partial<BoardElement> = {}) {
  return {
    id,
    kind,
    x: 10,
    y: 10,
    w: 20,
    h: 20,
    text: kind === "text" ? "Hello" : "",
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
  } satisfies BoardElement;
}

const products: BoardProduct[] = [
  { id: "p1", name: "Latte", price: "4.50", image: "", section: "Coffee" },
];

let latest: BoardElement[] = [];
const keep = (next: BoardElement[]) => {
  latest = next;
};

function Harness({ start }: { start: BoardElement[] }) {
  const [elements, setElements] = useState(start);
  return (
    <DesignWorkspace
      name="Lunch"
      elements={elements}
      products={products}
      library={[]}
      cardLook={look}
      columns={2}
      onBoardChange={() => {}}
      background="#121214"
      accent="#f5a623"
      ink="#ffffff"
      disabled={false}
      dirty={false}
      saving={false}
      publishing={false}
      canPublish
      publishReady
      onElements={(next) => {
        keep(next);
        setElements(next);
      }}
      onPoster={() => {}}
      onBoard={() => {}}
      onSave={() => {}}
      onPublish={() => {}}
      look={null}
      code={null}
      empty={null}
    />
  );
}

function layer(id: string) {
  const node = document.querySelector(`[data-layer="${id}"]`);
  if (!(node instanceof HTMLElement)) throw new Error(`no layer ${id}`);
  return node;
}

function key(code: string, init: KeyboardEventInit = {}) {
  act(() => {
    window.dispatchEvent(new KeyboardEvent("keydown", { code, bubbles: true, ...init }));
  });
}

/** In jsdom the well has no size, so the stage sits at zoom 1: screen pixels are TV pixels. */
function drag(node: HTMLElement, dx: number, dy: number) {
  fireEvent.pointerDown(node, { button: 0, clientX: 100, clientY: 100 });
  fireEvent.pointerMove(window, { clientX: 100 + dx / 2, clientY: 100 + dy / 2 });
  fireEvent.pointerMove(window, { clientX: 100 + dx, clientY: 100 + dy });
  fireEvent.pointerUp(window, { clientX: 100 + dx, clientY: 100 + dy });
}

describe("DesignWorkspace", () => {
  it("selects, drags, and undoes the drag as one step", () => {
    renderPage(<Harness start={[piece("a", "text")]} />);
    drag(layer("a"), 192, 0);
    expect(latest[0]?.x).toBeCloseTo(20);
    expect(screen.getByLabelText("X")).toHaveValue("384");
    key("KeyZ", { metaKey: true });
    expect(latest[0]?.x).toBeCloseTo(10);
    key("KeyZ", { metaKey: true, shiftKey: true });
    expect(latest[0]?.x).toBeCloseTo(20);
  });

  it("deletes, duplicates and undoes", () => {
    renderPage(<Harness start={[piece("a", "text"), piece("b", "badge", { x: 50 })]} />);
    fireEvent.pointerDown(layer("a"), { button: 0 });
    fireEvent.pointerUp(window);
    key("KeyD", { metaKey: true });
    expect(latest).toHaveLength(3);
    expect(latest[1]?.kind).toBe("text");
    expect(latest[1]?.x).toBeCloseTo(10 + (20 / 1920) * 100);
    key("Delete");
    expect(latest.map((el) => el.id)).toEqual(["a", "b"]);
    key("KeyZ", { metaKey: true });
    expect(latest).toHaveLength(3);
  });

  it("nudges with the arrows, Shift for ten pixels", () => {
    renderPage(<Harness start={[piece("a", "text")]} />);
    fireEvent.pointerDown(layer("a"), { button: 0 });
    fireEvent.pointerUp(window);
    key("ArrowRight", { shiftKey: true });
    key("ArrowDown");
    expect(latest[0]?.x).toBeCloseTo(10 + (10 / 1920) * 100);
    expect(latest[0]?.y).toBeCloseTo(10 + (1 / 1080) * 100);
  });

  it("opens a product's card on double-click and goes back with Escape", () => {
    renderPage(<Harness start={[piece("c", "product", { product_id: "p1", w: 22, h: 46 })]} />);
    fireEvent.doubleClick(layer("c"));
    expect(screen.getByRole("application", { name: "Card" })).toBeInTheDocument();
    expect(screen.getAllByText("Latte").length).toBeGreaterThan(0);
    key("Escape");
    expect(screen.getByRole("application", { name: "Board" })).toBeInTheDocument();
  });

  it("adds a title with T and selects it", () => {
    renderPage(<Harness start={[]} />);
    key("KeyT");
    expect(latest).toHaveLength(1);
    expect(latest[0]?.kind).toBe("text");
    expect(screen.getByLabelText("X")).toBeInTheDocument();
  });

  it("rotates from the handle around the box centre", () => {
    renderPage(<Harness start={[piece("a", "text")]} />);
    fireEvent.pointerDown(layer("a"), { button: 0 });
    fireEvent.pointerUp(window);
    const handle = document.querySelector('[data-handle="rotate"]');
    if (!(handle instanceof HTMLElement)) throw new Error("no rotate handle");
    fireEvent.pointerDown(handle, { button: 0, clientX: 384, clientY: 88 });
    fireEvent.pointerMove(window, { clientX: 512, clientY: 216 });
    fireEvent.pointerUp(window, { clientX: 512, clientY: 216 });
    expect(latest[0]?.rotation).toBe(90);
  });

  it("leaves a locked layer where it is", () => {
    renderPage(<Harness start={[piece("a", "text", { locked: true })]} />);
    fireEvent.pointerDown(layer("a"), { button: 0 });
    fireEvent.pointerUp(window);
    expect(screen.getByLabelText("X")).toHaveValue("192");
    drag(layer("a"), 192, 0);
    expect(screen.getByLabelText("X")).toHaveValue("192");
  });

  it("edits a layer's gradient and shadow", () => {
    renderPage(<Harness start={[piece("s", "shape", { color: "#ffffff" })]} />);
    fireEvent.pointerDown(layer("s"), { button: 0 });
    fireEvent.pointerUp(window);
    expect(screen.getByLabelText("Fill to")).toBeInTheDocument();
    expect(screen.getByLabelText("∠")).toBeDisabled();
    const fillTo = screen.getByLabelText("Fill to");
    fireEvent.focus(fillTo);
    fireEvent.change(fillTo, { target: { value: "334455" } });
    fireEvent.blur(fillTo);
    expect(latest[0]?.fill_to).toBe("#334455");
    const angle = screen.getByLabelText("∠");
    expect(angle).not.toBeDisabled();
    fireEvent.change(angle, { target: { value: "90" } });
    fireEvent.blur(angle);
    expect(latest[0]?.fill_angle).toBe(90);
    fireEvent.change(screen.getByLabelText("Blur"), { target: { value: "12" } });
    fireEvent.blur(screen.getByLabelText("Blur"));
    const shadow = screen.getByLabelText("Shadow");
    fireEvent.focus(shadow);
    fireEvent.change(shadow, { target: { value: "000000" } });
    fireEvent.blur(shadow);
    expect(latest[0]?.shadow).toMatchObject({ blur: 12, color: "#000000" });
  });

  it("paints a shape's gradient and shadow on the board", () => {
    renderPage(
      <Harness
        start={[
          piece("s", "shape", {
            color: "#ffffff",
            fill_to: "#000000",
            fill_angle: 0,
            shadow: { x: 4, y: 8, blur: 12, color: "#00000080" },
          }),
        ]}
      />,
    );
    expect(layer("s").style.boxShadow).toBe("4.8px 9.6px 14.4px #00000080");
    const face = layer("s").firstElementChild;
    expect(face).toBeInstanceOf(HTMLElement);
    expect((face as HTMLElement).style.background).toContain("linear-gradient(90deg");
  });
});
