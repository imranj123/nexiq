import {
  useEffect,
  useLayoutEffect,
  useRef,
  useState,
  type DragEvent,
  type PointerEvent as ReactPointerEvent,
  type ReactNode,
} from "react";
import { cn } from "@/lib/utils";
import {
  PartFace,
  PieceView,
  type BoardElement,
  type BoardProduct,
  type CardLook,
  type CardPart,
  type LibraryPicture,
} from "./designer/board-view";
import { findProduct, pageOf, PLACEHOLDER } from "./designer/board-data";
import {
  cardRow,
  clamp,
  STAGE_H,
  STAGE_W,
  stageScale,
  toPct,
  toPx,
} from "./designer/board-metrics";
import { LayersPanel } from "./designer/layers-panel";
import { chromeBoxStyle, EMPTY_CHROME, shadowStyle } from "./designer/chrome";
import { layerName, partName, PRODUCT_DRAG } from "./designer/names";
import {
  alignIds,
  arrange,
  contain,
  distributeIds,
  duplicateIds,
  freshId,
  moveIndex,
  nextPoints,
  nudgeIds,
  pasteItems,
  removeIds,
  type AlignMode,
  type Arrange,
  type Box,
} from "./designer/ops";
import { PropertiesPanel, type BoardPatch } from "./designer/properties-panel";
import { SelectionOverlay } from "./designer/selection-overlay";
import { bounds } from "./designer/snap";
import { Toolbar, type BoardTool, type CardTool } from "./designer/toolbar";
import { rectOf, useBoardEditor } from "./designer/use-board-editor";
import { useHistory } from "./designer/use-history";
import { useViewport } from "./designer/use-viewport";

/** The cloud's limits (`cleanStyle`, `cleanParts`). */
const MAX_ELEMENTS = 24;
const MAX_PARTS = 16;
/** Where a paste or a duplicate lands, from the original, in TV pixels. */
const OFFSET_PX = 20;
const SCALE = stageScale(STAGE_H);

type Clip = { kind: "elements"; items: BoardElement[] } | { kind: "parts"; items: CardPart[] };
/** Copied layers, kept while the page is open so they paste into another menu too. */
let clipboard: Clip | null = null;
const keepClip = (clip: Clip) => {
  clipboard = clip;
};
const takeClip = () => clipboard;

function cloneElement(el: BoardElement): BoardElement {
  return { ...el, id: freshId("el"), parts: el.parts.map((p) => ({ ...p, id: freshId("pt") })) };
}

function clonePart(part: CardPart): CardPart {
  return { ...part, id: freshId("pt"), points: part.points.map((p) => ({ ...p })) };
}

function newElement(
  kind: BoardElement["kind"],
  count: number,
  extra?: Partial<BoardElement>,
): BoardElement {
  return contain({
    id: freshId("el"),
    kind,
    x: kind === "bar" ? 0 : 8,
    y: 8 + (count % 10) * 4,
    w:
      kind === "products"
        ? 84
        : kind === "bar"
          ? 100
          : kind === "product" || kind === "shape" || kind === "image"
            ? 22
            : 40,
    h:
      kind === "products" || kind === "product"
        ? 46
        : kind === "shape" || kind === "image"
          ? 22
          : kind === "line"
            ? 4
            : 12,
    text:
      kind === "text" ? "Heading" : kind === "badge" ? "Offer" : kind === "bar" ? "SECTION" : "",
    size: kind === "text" ? 48 : 28,
    color: "",
    enter: kind === "badge" || kind === "product" ? "pop" : "rise",
    delay: Math.min(4000, count * 120),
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
    align: "start",
    shape: kind === "shape" ? "round" : "",
    fit: kind === "image" ? "cover" : "",
    source: kind === "image" ? "media" : "",
    media_id: "",
    ...(kind === "shape" ? { color: extra?.color ?? "" } : {}),
    ...(kind === "line" ? { stroke_width: 2 } : {}),
    ...extra,
  });
}

function newPart(kind: CardPart["kind"], count: number, extra?: Partial<CardPart>): CardPart {
  return contain({
    id: freshId("pt"),
    kind,
    x: 8,
    y: 8 + (count % 10) * 6,
    w: kind === "text" ? 70 : 36,
    h: kind === "text" ? 14 : 28,
    shape: kind === "shape" ? "round" : "",
    field: kind === "text" ? "text" : "",
    text: "",
    size: kind === "text" ? 28 : 0,
    color: kind === "shape" ? "#ffffff" : "",
    align: "start",
    fit: kind === "text" ? "" : "cover",
    source: kind === "image" ? "media" : "",
    media_id: "",
    points: [],
    fade: "",
    angle: 0,
    end: "",
    ...EMPTY_CHROME,
    ...extra,
  });
}

/** A card's size in TV pixels: the layer's box, or one card of a template row. */
function cardStage(card: BoardElement, products: BoardProduct[]) {
  const w = toPx(card.w, STAGE_W);
  const h = toPx(card.h, STAGE_H);
  if (card.kind === "product") return { w, h };
  const sections = pageOf(card, products);
  const count = sections.reduce((n, s) => n + s.items.length, 0);
  const row = cardRow(
    w,
    h,
    count,
    card.size,
    SCALE,
    sections.length === 1 && Boolean(sections[0]?.name),
  );
  return { w: row.cardW, h: row.cardH };
}

function typing(target: EventTarget | null) {
  return (
    target instanceof HTMLElement &&
    (target.isContentEditable ||
      /^(INPUT|TEXTAREA|SELECT)$/.test(target.tagName) ||
      Boolean(target.closest("[role=menu],[role=listbox],[role=dialog]")))
  );
}

function focusField(id: string) {
  requestAnimationFrame(() => {
    const node = document.getElementById(id);
    if (node instanceof HTMLInputElement) {
      node.focus();
      node.select();
    }
  });
}

/**
 * The menu's screen, filling the viewport: layers, the board as the TV draws
 * it, and the properties of what's selected. The page around it does not scroll.
 */
export function DesignWorkspace({
  name,
  elements,
  products,
  library,
  cardLook,
  onBoardChange,
  background,
  accent,
  ink,
  disabled,
  dirty,
  saving,
  publishing,
  canPublish,
  publishReady,
  onElements,
  onPoster,
  onBoard,
  onSave,
  onPublish,
  look,
  code,
  empty,
}: {
  name: string;
  elements: BoardElement[];
  products: BoardProduct[];
  library: LibraryPicture[];
  cardLook: CardLook;
  columns: number;
  onBoardChange: (patch: BoardPatch) => void;
  background: string;
  accent: string;
  ink: string;
  disabled: boolean;
  dirty: boolean;
  saving: boolean;
  publishing: boolean;
  canPublish: boolean;
  publishReady: boolean;
  onElements: (elements: BoardElement[]) => void;
  onPoster: () => void;
  onBoard: () => void;
  onSave: () => void;
  onPublish: () => void;
  look: ReactNode;
  code: ReactNode;
  empty: ReactNode;
}) {
  const [selected, setSelected] = useState<string[]>([]);
  const [cardId, setCardId] = useState<string | null>(null);
  const [partIds, setPartIds] = useState<string[]>([]);
  const [pointEdit, setPointEdit] = useState<string | null>(null);
  const [hoverId, setHoverId] = useState<string | null>(null);
  const history = useHistory(elements, onElements);
  const well = useRef<HTMLDivElement>(null);

  const card =
    elements.find((el) => el.id === cardId && (el.kind === "product" || el.kind === "products")) ??
    null;
  const stage = card ? cardStage(card, products) : { w: STAGE_W, h: STAGE_H };
  const viewport = useViewport(well, stage);
  const { view } = viewport;
  const items: Box[] = card ? card.parts : elements;
  const sel = card ? partIds : selected;
  const setSel = card ? setPartIds : setSelected;
  const cardProduct = !card
    ? PLACEHOLDER
    : card.kind === "products"
      ? (pageOf(card, products).flatMap((s) => s.items)[0] ?? PLACEHOLDER)
      : (findProduct(products, card.product_id) ?? PLACEHOLDER);
  const bg = /^#[0-9A-Fa-f]{6}$/.test(background) ? background : "#121214";

  const commitItems = (next: Box[], key: string | null = null) => {
    if (card) {
      const parts = next as CardPart[];
      history.commit(
        elements.map((el) => (el.id === card.id ? { ...el, parts } : el)),
        key,
      );
    } else {
      history.commit(next as BoardElement[], key);
    }
  };

  const editor = useBoardEditor<Box>({
    items,
    stage,
    zoom: view.zoom,
    disabled,
    selected: sel,
    onSelect: (ids) => {
      setSel(ids);
      setPointEdit(null);
    },
    onChange: commitItems,
    onEnd: history.seal,
    toStage: viewport.toStage,
  });

  function enterCard(id: string) {
    const el = elements.find((item) => item.id === id);
    if (!el || (el.kind !== "product" && el.kind !== "products")) return;
    if (el.kind === "product" && el.parts.length === 0 && el.w > el.h && !disabled) {
      history.commit(
        elements.map((item) => (item.id === id ? contain({ ...item, w: 22, h: 46 }) : item)),
      );
    }
    setSelected([id]);
    setCardId(id);
    setPartIds([]);
    setPointEdit(null);
  }

  function exitCard() {
    if (cardId) setSelected([cardId]);
    setCardId(null);
    setPartIds([]);
    setPointEdit(null);
  }

  function addElement(kind: BoardElement["kind"], extra?: Partial<BoardElement>) {
    if (disabled || elements.length >= MAX_ELEMENTS) return;
    const piece = newElement(kind, elements.length, extra);
    history.commit([...elements, piece]);
    setCardId(null);
    setSelected([piece.id]);
  }

  function addPart(kind: CardPart["kind"], extra?: Partial<CardPart>) {
    if (!card || disabled || card.parts.length >= MAX_PARTS) return;
    const part = newPart(kind, card.parts.length, extra);
    commitItems([...card.parts, part]);
    setPartIds([part.id]);
  }

  function boardTool(tool: BoardTool) {
    addElement(tool);
  }

  function cardTool(tool: CardTool) {
    if (tool === "shape") addPart("shape", { color: accent });
    else if (tool === "picture") addPart("image", { x: 60, y: 8, w: 32, h: 24, source: "media" });
    else if (tool === "words") addPart("text", { field: "text", text: "Line" });
    else if (tool === "name") addPart("text", { field: "name", y: 58, w: 84, h: 12 });
    else if (tool === "price") addPart("text", { field: "price", y: 72, w: 44, h: 12 });
    else addPart("text", { field: "description", y: 84, w: 84, h: 12, size: 16 });
  }

  /** Open a product's card, adding the product to the board first if it isn't there. */
  function editProduct(productId: string) {
    if (disabled) return;
    const existing = elements.find((el) => el.kind === "product" && el.product_id === productId);
    if (existing) return enterCard(existing.id);
    if (elements.length >= MAX_ELEMENTS) return;
    const piece = newElement("product", elements.length, { product_id: productId, x: 39, y: 27 });
    history.commit([...elements, piece]);
    setSelected([piece.id]);
    setCardId(piece.id);
    setPartIds([]);
  }

  function remove() {
    if (disabled || !sel.length) return;
    const unlocked = sel.filter((id) => !items.find((item) => item.id === id)?.locked);
    if (!unlocked.length) return;
    commitItems(removeIds(items, unlocked));
    setSel([]);
    setPointEdit(null);
  }

  function duplicate() {
    if (disabled || !sel.length) return;
    const offset = { x: toPct(OFFSET_PX, stage.w), y: toPct(OFFSET_PX, stage.h) };
    const out = card
      ? duplicateIds(card.parts, sel, clonePart, offset, MAX_PARTS)
      : duplicateIds(elements, sel, cloneElement, offset, MAX_ELEMENTS);
    if (!out.ids.length) return;
    commitItems(out.items);
    setSel(out.ids);
  }

  function copy() {
    if (!sel.length) return;
    keepClip(
      card
        ? { kind: "parts", items: card.parts.filter((p) => sel.includes(p.id)) }
        : { kind: "elements", items: elements.filter((el) => sel.includes(el.id)) },
    );
  }

  function paste() {
    const clip = takeClip();
    if (disabled || !clip) return;
    const offset = { x: toPct(OFFSET_PX, stage.w), y: toPct(OFFSET_PX, stage.h) };
    if (card && clip.kind === "parts") {
      const out = pasteItems(card.parts, clip.items, clonePart, offset, MAX_PARTS);
      if (!out.ids.length) return;
      commitItems(out.items);
      setPartIds(out.ids);
    } else if (!card && clip.kind === "elements") {
      const out = pasteItems(elements, clip.items, cloneElement, offset, MAX_ELEMENTS);
      if (!out.ids.length) return;
      commitItems(out.items);
      setSelected(out.ids);
    }
  }

  function arrangeSel(how: Arrange) {
    if (disabled || !sel.length) return;
    commitItems(arrange(items, sel, how));
  }

  function alignSel(mode: AlignMode) {
    if (disabled || !sel.length) return;
    commitItems(alignIds(items, sel, mode));
  }

  function distributeSel(axis: "x" | "y") {
    if (disabled) return;
    commitItems(distributeIds(items, sel, axis));
  }

  function patchElement(id: string, change: Partial<BoardElement>, key: string | null = null) {
    const geometry = "x" in change || "y" in change || "w" in change || "h" in change;
    history.commit(
      elements.map((el) => {
        if (el.id !== id) return el;
        const next = { ...el, ...change, parts: change.parts ?? el.parts };
        return geometry ? contain(next) : next;
      }),
      key,
    );
  }

  function patchPart(id: string, change: Partial<CardPart>, key: string | null = null) {
    if (!card) return;
    const geometry = "x" in change || "y" in change || "w" in change || "h" in change;
    commitItems(
      card.parts.map((part) => {
        if (part.id !== id) return part;
        const next = { ...part, ...change };
        return geometry ? contain(next) : next;
      }),
      key,
    );
  }

  function openItem(id: string) {
    if (card) {
      const part = card.parts.find((p) => p.id === id);
      if (!part) return;
      if (part.kind === "shape" && !disabled) {
        if ((part.points ?? []).length < 3) patchPart(part.id, { points: nextPoints([]) });
        setPartIds([part.id]);
        setPointEdit(part.id);
      } else if (part.kind === "text" && part.field === "text") {
        focusField("part-text");
      }
      return;
    }
    const el = elements.find((item) => item.id === id);
    if (!el) return;
    if (el.kind === "product" || el.kind === "products") enterCard(el.id);
    else focusField("layer-text");
  }

  function dropProduct(event: DragEvent) {
    const id = event.dataTransfer.getData(PRODUCT_DRAG);
    if (!id || card || disabled) return;
    event.preventDefault();
    const at = viewport.toStage(event.clientX, event.clientY);
    addElement("product", {
      product_id: id,
      photo: "cutout",
      x: clamp(toPct(at.x, STAGE_W) - 11, 0, 78),
      y: clamp(toPct(at.y, STAGE_H) - 23, 0, 54),
    });
  }

  const pointPart = card && pointEdit ? card.parts.find((p) => p.id === pointEdit) : undefined;
  function dragPoint(event: ReactPointerEvent, index: number) {
    if (!pointPart || disabled) return;
    event.preventDefault();
    event.stopPropagation();
    const rect = rectOf(pointPart, stage);
    const key = `points:${Date.now()}`;
    const id = pointPart.id;
    const move = (e: PointerEvent) => {
      const at = viewport.toStage(e.clientX, e.clientY);
      const x = Math.round(clamp(((at.x - rect.x) / Math.max(1, rect.w)) * 100, 0, 100) * 2) / 2;
      const y = Math.round(clamp(((at.y - rect.y) / Math.max(1, rect.h)) * 100, 0, 100) * 2) / 2;
      const latest = latestRef.current;
      const part = latest.card?.parts.find((p) => p.id === id);
      if (!part) return;
      latest.patchPart(
        id,
        { points: part.points.map((p, i) => (i === index ? { x, y } : p)) },
        key,
      );
    };
    const up = () => {
      window.removeEventListener("pointermove", move);
      window.removeEventListener("pointerup", up);
      history.seal();
    };
    window.addEventListener("pointermove", move);
    window.addEventListener("pointerup", up);
  }

  function onKey(event: KeyboardEvent) {
    if (typing(event.target)) return;
    const mod = event.metaKey || event.ctrlKey;
    const code = event.code;
    const handled = () => event.preventDefault();
    if (mod && code === "KeyZ") {
      handled();
      if (event.shiftKey) history.redo();
      else history.undo();
    } else if (mod && code === "KeyY") {
      handled();
      history.redo();
    } else if (mod && code === "KeyC") {
      copy();
    } else if (mod && code === "KeyX") {
      copy();
      remove();
    } else if (mod && code === "KeyV") {
      handled();
      paste();
    } else if (mod && code === "KeyD") {
      handled();
      duplicate();
    } else if (mod && code === "KeyA") {
      handled();
      setSel(items.map((item) => item.id));
    } else if (mod && (code === "BracketRight" || code === "BracketLeft")) {
      handled();
      const up = code === "BracketRight";
      arrangeSel(event.shiftKey ? (up ? "front" : "back") : up ? "forward" : "backward");
    } else if (mod && (code === "Equal" || code === "NumpadAdd")) {
      handled();
      viewport.zoomTo(view.zoom * 1.25);
    } else if (mod && (code === "Minus" || code === "NumpadSubtract")) {
      handled();
      viewport.zoomTo(view.zoom / 1.25);
    } else if (mod && code === "Digit0") {
      handled();
      viewport.zoomTo(1);
    } else if (mod) {
      return;
    } else if (event.shiftKey && code === "Digit1") {
      handled();
      viewport.fit();
    } else if (event.shiftKey && code === "Digit0") {
      handled();
      viewport.zoomTo(1);
    } else if (code === "Delete" || code === "Backspace") {
      handled();
      remove();
    } else if (code.startsWith("Arrow")) {
      const moving = sel.filter((id) => !items.find((item) => item.id === id)?.locked);
      if (!moving.length || disabled) return;
      handled();
      const step = event.shiftKey ? 10 : 1;
      const dx = code === "ArrowLeft" ? -step : code === "ArrowRight" ? step : 0;
      const dy = code === "ArrowUp" ? -step : code === "ArrowDown" ? step : 0;
      commitItems(
        nudgeIds(items, moving, toPct(dx, stage.w), toPct(dy, stage.h)),
        `nudge:${moving.join(",")}`,
      );
    } else if (code === "Escape") {
      if (pointEdit) setPointEdit(null);
      else if (sel.length) setSel([]);
      else if (card) exitCard();
    } else if (code === "Enter") {
      const only = sel.length === 1 ? sel[0] : undefined;
      if (only && !(event.target instanceof HTMLButtonElement)) {
        handled();
        openItem(only);
      }
    } else if (code === "KeyT") {
      if (card) cardTool("words");
      else boardTool("text");
    } else if (code === "KeyR") {
      if (card) cardTool("shape");
      else boardTool("shape");
    } else if (event.shiftKey && code === "KeyH") {
      handled();
      const on = !sel.some((id) => items.find((item) => item.id === id)?.hidden);
      commitItems(
        items.map((item) => (sel.includes(item.id) ? { ...item, hidden: on } : item)),
        `hide:${sel.join(",")}`,
      );
    } else if (event.shiftKey && code === "KeyL") {
      handled();
      const on = !sel.some((id) => items.find((item) => item.id === id)?.locked);
      commitItems(
        items.map((item) => (sel.includes(item.id) ? { ...item, locked: on } : item)),
        `lock:${sel.join(",")}`,
      );
    }
  }

  const latestRef = useRef({ onKey, card, patchPart });
  useLayoutEffect(() => {
    latestRef.current = { onKey, card, patchPart };
  });
  useEffect(() => {
    const listen = (event: KeyboardEvent) => latestRef.current.onKey(event);
    window.addEventListener("keydown", listen);
    return () => window.removeEventListener("keydown", listen);
  }, []);

  const selectedRects = items
    .filter((item) => sel.includes(item.id))
    .map((item) => rectOf(item, stage));
  const hovered =
    !editor.dragging && hoverId && !sel.includes(hoverId)
      ? items.find((i) => i.id === hoverId)
      : undefined;
  const selectedElements = elements.filter((el) => selected.includes(el.id));
  const selectedParts = card ? card.parts.filter((p) => partIds.includes(p.id)) : [];

  return (
    <div className="flex h-full min-h-0 w-full min-w-0 flex-1 flex-col overflow-hidden">
      <Toolbar
        name={name}
        cardName={
          card
            ? card.kind === "products"
              ? `${layerName(card, products)} template`
              : cardProduct.name
            : null
        }
        zoom={view.zoom}
        disabled={disabled}
        dirty={dirty}
        saving={saving}
        publishing={publishing}
        canPublish={canPublish}
        publishReady={publishReady}
        canUndo={history.canUndo}
        canRedo={history.canRedo}
        cardFull={Boolean(card && card.parts.length >= MAX_PARTS)}
        onExitCard={exitCard}
        onBoardTool={boardTool}
        onCardTool={cardTool}
        onPoster={() => {
          history.checkpoint();
          onPoster();
          setSelected([]);
        }}
        onBoard={() => {
          history.checkpoint();
          onBoard();
          setSelected([]);
        }}
        onList={() => {
          history.commit([]);
          setSelected([]);
        }}
        onUndo={history.undo}
        onRedo={history.redo}
        onZoom={(z) =>
          viewport.zoomTo(z === "in" ? view.zoom * 1.25 : z === "out" ? view.zoom / 1.25 : z)
        }
        onFit={viewport.fit}
        onSave={onSave}
        onPublish={onPublish}
      />
      <div className="grid min-h-0 min-w-0 flex-1 grid-cols-[minmax(0,15rem)_minmax(0,1fr)_minmax(0,18rem)] overflow-hidden">
        <aside
          aria-label="Layers and assets"
          className="flex min-h-0 min-w-0 flex-col border-r bg-background"
        >
          <LayersPanel
            elements={elements}
            products={products}
            library={library}
            selected={selected}
            cardId={cardId}
            partIds={partIds}
            hoverId={hoverId}
            disabled={disabled}
            onSelect={(id, additive) => {
              if (card) exitCard();
              setSelected((cur) =>
                additive ? (cur.includes(id) ? cur.filter((x) => x !== id) : [...cur, id]) : [id],
              );
            }}
            onSelectPart={(id, partId, additive) => {
              if (cardId !== id) enterCard(id);
              setPartIds((cur) =>
                additive && cardId === id
                  ? cur.includes(partId)
                    ? cur.filter((x) => x !== partId)
                    : [...cur, partId]
                  : [partId],
              );
            }}
            onOpenCard={enterCard}
            onHover={setHoverId}
            onReorder={(from, to) => history.commit(moveIndex(elements, from, to))}
            onReorderParts={(id, from, to) =>
              history.commit(
                elements.map((el) =>
                  el.id === id ? { ...el, parts: moveIndex(el.parts, from, to) } : el,
                ),
              )
            }
            onAddProduct={(id) =>
              addElement("product", { product_id: id, photo: "cutout", x: 39, y: 27 })
            }
            onEditProduct={editProduct}
            onAddPicture={(media_id) => {
              if (card) {
                addPart("image", { media_id, source: "media", x: 60, y: 8, w: 32, h: 24 });
              } else {
                addElement("image", { media_id, source: "media", fit: "cover" });
              }
            }}
            onPatch={(id, patch) =>
              patchElement(id, patch, `${id}:${Object.keys(patch).join(",")}`)
            }
            onPatchPart={(cardId, partId, patch) => {
              history.commit(
                elements.map((el) =>
                  el.id === cardId
                    ? {
                        ...el,
                        parts: el.parts.map((part) =>
                          part.id === partId ? { ...part, ...patch } : part,
                        ),
                      }
                    : el,
                ),
                `${partId}:${Object.keys(patch).join(",")}`,
              );
            }}
          />
        </aside>
        <div
          ref={well}
          role="application"
          aria-label={card ? "Card" : "Board"}
          data-testid="design-well"
          className={cn(
            "relative min-h-0 min-w-0 touch-none overflow-hidden bg-muted/50 bg-[radial-gradient(circle,var(--border)_1px,transparent_1px)] [background-size:16px_16px] select-none",
            viewport.panning ? "cursor-grabbing" : viewport.spaceDown ? "cursor-grab" : "",
          )}
          onPointerDownCapture={(event) => {
            history.seal();
            viewport.panStart(event);
          }}
          onPointerDown={editor.startMarquee}
          onDragOver={(event) => {
            if (!card && event.dataTransfer.types.includes(PRODUCT_DRAG)) event.preventDefault();
          }}
          onDrop={dropProduct}
        >
          <div
            data-testid="stage"
            className="absolute top-0 left-0 overflow-hidden shadow-[0_1px_3px_rgb(0_0_0/0.2),0_8px_32px_rgb(0_0_0/0.12)]"
            style={{
              width: stage.w,
              height: stage.h,
              background: bg,
              transform: `translate(${view.x}px, ${view.y}px) scale(${view.zoom})`,
              transformOrigin: "0 0",
            }}
          >
            {card
              ? card.parts.map((part) => (
                  <div
                    key={part.id}
                    data-layer={part.id}
                    className={cn(
                      "absolute",
                      disabled || part.locked ? "cursor-default" : "cursor-move",
                    )}
                    style={{
                      left: `${part.x}%`,
                      top: `${part.y}%`,
                      width: `${part.w}%`,
                      height: `${part.h}%`,
                      ...chromeBoxStyle(part),
                      ...shadowStyle(part, SCALE),
                    }}
                    onPointerDown={(event) => editor.startMove(event, part.id)}
                    onPointerEnter={() => setHoverId(part.id)}
                    onPointerLeave={() => setHoverId(null)}
                    onDoubleClick={() => openItem(part.id)}
                  >
                    <PartFace
                      part={part}
                      product={cardProduct}
                      library={library}
                      look={cardLook}
                      scale={SCALE}
                      width={toPx(part.w, stage.w)}
                      height={toPx(part.h, stage.h)}
                    />
                  </div>
                ))
              : elements.map((el) => (
                  <div
                    key={el.id}
                    data-layer={el.id}
                    className={cn(
                      "absolute",
                      disabled || el.locked ? "cursor-default" : "cursor-move",
                    )}
                    style={{
                      left: `${el.x}%`,
                      top: `${el.y}%`,
                      width: `${el.w}%`,
                      height: `${el.h}%`,
                      ...chromeBoxStyle(el),
                      ...shadowStyle(el, SCALE),
                    }}
                    onPointerDown={(event) => editor.startMove(event, el.id)}
                    onPointerEnter={() => setHoverId(el.id)}
                    onPointerLeave={() => setHoverId(null)}
                    onDoubleClick={() => openItem(el.id)}
                  >
                    <PieceView
                      element={el}
                      products={products}
                      library={library}
                      look={cardLook}
                      scale={SCALE}
                      width={toPx(el.w, STAGE_W)}
                      height={toPx(el.h, STAGE_H)}
                    />
                  </div>
                ))}
            {card && card.kind === "product" && card.parts.length === 0 ? (
              <div className="pointer-events-none absolute inset-0 opacity-40">
                <PieceView
                  element={card}
                  products={products}
                  library={library}
                  look={cardLook}
                  scale={SCALE}
                  width={stage.w}
                  height={stage.h}
                />
              </div>
            ) : null}
          </div>
          <SelectionOverlay
            view={view}
            hover={hovered ? rectOf(hovered, stage) : null}
            selected={selectedRects}
            box={bounds(selectedRects)}
            guides={editor.guides}
            gaps={editor.gaps}
            marquee={editor.marquee}
            editable={!disabled}
            showHandles={!pointEdit && sel.some((id) => !items.find((i) => i.id === id)?.locked)}
            points={pointPart?.points ?? []}
            onHandle={editor.startResize}
            onRotate={editor.startRotate}
            onPoint={dragPoint}
          />
          {!card && elements.length === 0 ? (
            <div className="absolute top-1/2 left-1/2 w-[min(28rem,80%)] -translate-x-1/2 -translate-y-1/2 rounded-xl border bg-background p-4 shadow-sm">
              <p className="mb-3 text-sm text-muted-foreground">
                No layers yet, so the screen shows the menu as a list. Add a title or products from
                the toolbar, or pick a template.
              </p>
              {empty}
            </div>
          ) : null}
          {card && card.parts.length === 0 ? (
            <p className="pointer-events-none absolute top-2 left-1/2 max-w-[calc(100%-1.5rem)] -translate-x-1/2 truncate rounded-full bg-background px-3 py-1 text-xs text-muted-foreground shadow-sm">
              This card uses the preset look. Add a shape, words or a picture to draw your own.
            </p>
          ) : null}
          <p className="pointer-events-none absolute bottom-2 left-3 text-[11px] text-muted-foreground">
            {pointEdit && pointPart
              ? `Editing the points of ${partName(pointPart, library)}. Esc to stop.`
              : "Space+drag to pan · ⌘/Ctrl+scroll to zoom · Shift+1 to fit"}
          </p>
        </div>
        <aside
          aria-label="Properties"
          className="min-h-0 min-w-0 overflow-x-hidden overflow-y-auto border-l bg-background"
        >
          <PropertiesPanel
            mode={card ? "card" : "board"}
            selected={selectedElements}
            card={card}
            parts={selectedParts}
            stage={stage}
            products={products}
            library={library}
            cardLook={cardLook}
            accent={accent}
            ink={ink}
            disabled={disabled}
            look={look}
            code={code}
            onPatch={patchElement}
            onPatchPart={patchPart}
            onBoardChange={onBoardChange}
            onAlign={alignSel}
            onDistribute={distributeSel}
            onArrange={arrangeSel}
            onDuplicate={duplicate}
            onRemove={remove}
            onEditCard={enterCard}
            onDone={history.seal}
          />
        </aside>
      </div>
    </div>
  );
}
