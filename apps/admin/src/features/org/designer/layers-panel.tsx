import {
  useEffect,
  useRef,
  useState,
  type DragEvent,
  type MouseEvent,
  type ReactNode,
} from "react";
import {
  ChevronDown,
  ChevronRight,
  Eye,
  EyeOff,
  ImageIcon,
  LayoutList,
  Lock,
  Minus,
  Pencil,
  Plus,
  Slash,
  Square,
  Tag,
  Type,
  Unlock,
} from "lucide-react";
import { Button } from "@/components/ui/button";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { cn } from "@/lib/utils";
import type { BoardElement, BoardProduct, CardPart, LibraryPicture } from "./board-view";
import { layerName, partName, PRODUCT_DRAG } from "./names";

const LAYER_DRAG = "application/x-nexiq-layer";
const PART_DRAG = "application/x-nexiq-part";

export type LayerPatch = {
  name?: string;
  hidden?: boolean;
  locked?: boolean;
};

function ChromeToggles({
  name,
  hidden,
  locked,
  disabled,
  onPatch,
}: {
  name: string;
  hidden: boolean;
  locked: boolean;
  disabled: boolean;
  onPatch: (patch: LayerPatch) => void;
}) {
  return (
    <>
      <button
        type="button"
        aria-label={hidden ? `Show ${name}` : `Hide ${name}`}
        title={hidden ? "Show" : "Hide (Shift+H)"}
        disabled={disabled}
        className={cn(
          "flex size-5 shrink-0 items-center justify-center rounded text-muted-foreground hover:text-foreground",
          hidden ? "opacity-100" : "opacity-0 group-hover:opacity-100 focus-visible:opacity-100",
        )}
        onPointerDown={(event) => event.stopPropagation()}
        onClick={(event) => {
          event.stopPropagation();
          onPatch({ hidden: !hidden });
        }}
      >
        {hidden ? <EyeOff className="size-3" /> : <Eye className="size-3" />}
      </button>
      <button
        type="button"
        aria-label={locked ? `Unlock ${name}` : `Lock ${name}`}
        title={locked ? "Unlock" : "Lock (Shift+L)"}
        disabled={disabled}
        className={cn(
          "flex size-5 shrink-0 items-center justify-center rounded text-muted-foreground hover:text-foreground",
          locked ? "opacity-100" : "opacity-0 group-hover:opacity-100 focus-visible:opacity-100",
        )}
        onPointerDown={(event) => event.stopPropagation()}
        onClick={(event) => {
          event.stopPropagation();
          onPatch({ locked: !locked });
        }}
      >
        {locked ? <Lock className="size-3" /> : <Unlock className="size-3" />}
      </button>
    </>
  );
}

function LayerLabel({
  name,
  pressed,
  disabled,
  onSelect,
  onRename,
  children,
}: {
  name: string;
  pressed: boolean;
  disabled: boolean;
  onSelect: (additive: boolean) => void;
  onRename: (name: string) => void;
  children: ReactNode;
}) {
  const [draft, setDraft] = useState<string | null>(null);
  const live = useRef<string | null>(null);
  const field = useRef<HTMLInputElement>(null);
  const editing = draft !== null;
  useEffect(() => {
    if (!editing) return;
    field.current?.focus();
    field.current?.select();
  }, [editing]);
  function finish(save: boolean) {
    const value = live.current;
    live.current = null;
    setDraft(null);
    if (save && value !== null) onRename(value.slice(0, 40));
  }
  if (draft !== null) {
    return (
      <input
        ref={field}
        aria-label="Layer name"
        value={draft}
        maxLength={40}
        disabled={disabled}
        className="h-6 min-w-0 flex-1 rounded-sm border bg-background px-1 text-xs"
        onChange={(event) => {
          const next = event.target.value.slice(0, 40);
          live.current = next;
          setDraft(next);
        }}
        onBlur={() => finish(true)}
        onPointerDown={(event) => event.stopPropagation()}
        onKeyDown={(event) => {
          if (event.key === "Enter") {
            event.preventDefault();
            finish(true);
          } else if (event.key === "Escape") {
            event.preventDefault();
            event.stopPropagation();
            finish(false);
          }
        }}
      />
    );
  }
  return (
    <button
      type="button"
      className="flex min-w-0 flex-1 items-center gap-2 text-left"
      aria-pressed={pressed}
      disabled={disabled}
      onClick={(event: MouseEvent) => onSelect(event.shiftKey || event.metaKey)}
      onDoubleClick={(event) => {
        event.preventDefault();
        event.stopPropagation();
        if (disabled) return;
        live.current = name;
        setDraft(name);
      }}
    >
      {children}
      <span className="min-w-0 flex-1 truncate">{name}</span>
    </button>
  );
}

export function LayerIcon({ kind }: { kind: BoardElement["kind"] | CardPart["kind"] }) {
  const Icon =
    kind === "badge"
      ? Tag
      : kind === "bar"
        ? Minus
        : kind === "products"
          ? LayoutList
          : kind === "product" || kind === "image"
            ? ImageIcon
            : kind === "shape"
              ? Square
              : kind === "line"
                ? Slash
                : Type;
  return <Icon className="size-3.5 shrink-0 text-muted-foreground" aria-hidden="true" />;
}

function ProductMark({ image }: { image: string }) {
  if (image) return <img src={image} alt="" className="size-5 shrink-0 rounded object-contain" />;
  return <ImageIcon className="size-3.5 shrink-0 text-muted-foreground" aria-hidden="true" />;
}

function reorderProps(
  kind: string,
  index: number,
  disabled: boolean,
  onMove: (from: number, to: number) => void,
) {
  return {
    draggable: !disabled,
    onDragStart: (event: DragEvent) => {
      event.dataTransfer.setData(kind, String(index));
      event.dataTransfer.effectAllowed = "move";
    },
    onDragOver: (event: DragEvent) => {
      if (event.dataTransfer.types.includes(kind)) event.preventDefault();
    },
    onDrop: (event: DragEvent) => {
      const from = Number(event.dataTransfer.getData(kind));
      if (Number.isInteger(from)) onMove(from, index);
    },
  };
}

/**
 * The left side: every layer in stacking order, front at the top, with a
 * product's card open to its parts; and the menu's products and pictures.
 */
export function LayersPanel({
  elements,
  products,
  library,
  selected,
  cardId,
  partIds,
  hoverId,
  disabled,
  onSelect,
  onSelectPart,
  onOpenCard,
  onHover,
  onReorder,
  onReorderParts,
  onAddProduct,
  onEditProduct,
  onAddPicture,
  onPatch,
  onPatchPart,
}: {
  elements: BoardElement[];
  products: BoardProduct[];
  library: LibraryPicture[];
  selected: string[];
  cardId: string | null;
  partIds: string[];
  hoverId: string | null;
  disabled: boolean;
  onSelect: (id: string, additive: boolean) => void;
  onSelectPart: (cardId: string, partId: string, additive: boolean) => void;
  onOpenCard: (id: string) => void;
  onHover: (id: string | null) => void;
  onReorder: (from: number, to: number) => void;
  onReorderParts: (cardId: string, from: number, to: number) => void;
  onAddProduct: (id: string) => void;
  onEditProduct: (id: string) => void;
  onAddPicture: ((id: string) => void) | null;
  onPatch: (id: string, patch: LayerPatch) => void;
  onPatchPart: (cardId: string, partId: string, patch: LayerPatch) => void;
}) {
  const [open, setOpen] = useState<Record<string, boolean>>({});
  const onMenu = products.filter(
    (p, i) => p.section !== undefined && products.findIndex((q) => q.id === p.id) === i,
  );
  const front = elements.map((el, index) => ({ el, index })).reverse();
  return (
    <Tabs defaultValue="layers" className="flex min-h-0 flex-1 flex-col gap-0">
      <TabsList className="m-2 grid h-8 w-auto grid-cols-2">
        <TabsTrigger value="layers" className="text-xs">
          Layers
        </TabsTrigger>
        <TabsTrigger value="assets" className="text-xs">
          Assets
        </TabsTrigger>
      </TabsList>
      <TabsContent value="layers" className="min-h-0 overflow-y-auto px-2 pb-3">
        {front.length === 0 ? (
          <p className="px-2 py-1 text-xs text-muted-foreground">
            No layers: the screen shows the menu as a list. Add a title or products from the
            toolbar, or pick a template.
          </p>
        ) : null}
        <ul className="grid gap-px" aria-label="Layers">
          {front.map(({ el, index }) => {
            const card = el.kind === "product" || el.kind === "products";
            const expanded = card && el.parts.length > 0 && (open[el.id] ?? cardId === el.id);
            const product = products.find((p) => p.id === el.product_id);
            const label = layerName(el, products);
            return (
              <li key={el.id}>
                <div
                  className={cn(
                    "group flex h-7 items-center gap-1 rounded-md pr-1 text-xs",
                    el.hidden && "opacity-50",
                    selected.includes(el.id) && cardId === null
                      ? "bg-accent text-accent-foreground"
                      : cardId === el.id
                        ? "bg-muted"
                        : hoverId === el.id
                          ? "bg-muted/60"
                          : "hover:bg-muted/60",
                  )}
                  onPointerEnter={() => onHover(el.id)}
                  onPointerLeave={() => onHover(null)}
                  {...reorderProps(LAYER_DRAG, index, disabled, onReorder)}
                >
                  {card && el.parts.length > 0 ? (
                    <button
                      type="button"
                      aria-label={expanded ? "Close card" : "Open card"}
                      className="flex size-5 shrink-0 items-center justify-center text-muted-foreground"
                      onClick={() => setOpen((o) => ({ ...o, [el.id]: !expanded }))}
                    >
                      {expanded ? (
                        <ChevronDown className="size-3" />
                      ) : (
                        <ChevronRight className="size-3" />
                      )}
                    </button>
                  ) : (
                    <span className="w-5 shrink-0" />
                  )}
                  <LayerLabel
                    name={label}
                    pressed={selected.includes(el.id)}
                    disabled={disabled}
                    onSelect={(additive) => onSelect(el.id, additive)}
                    onRename={(name) => onPatch(el.id, { name })}
                  >
                    {el.kind === "product" ? (
                      <ProductMark image={product?.image ?? ""} />
                    ) : (
                      <LayerIcon kind={el.kind} />
                    )}
                  </LayerLabel>
                  <ChromeToggles
                    name={label}
                    hidden={el.hidden}
                    locked={el.locked}
                    disabled={disabled}
                    onPatch={(patch) => onPatch(el.id, patch)}
                  />
                  {card ? (
                    <button
                      type="button"
                      aria-label={`Edit ${label} card`}
                      title="Edit the card (Enter)"
                      className="flex size-5 shrink-0 items-center justify-center rounded text-muted-foreground opacity-0 group-hover:opacity-100 hover:text-foreground focus-visible:opacity-100"
                      onClick={() => onOpenCard(el.id)}
                    >
                      <Pencil className="size-3" />
                    </button>
                  ) : null}
                </div>
                {expanded ? (
                  <ul className="grid gap-px" aria-label={`${layerName(el, products)} parts`}>
                    {el.parts
                      .map((part, i) => ({ part, i }))
                      .reverse()
                      .map(({ part, i }) => {
                        const label = partName(part, library);
                        return (
                          <li
                            key={part.id}
                            className={cn(
                              "group flex h-7 items-center rounded-md pl-9 pr-1 text-xs",
                              part.hidden && "opacity-50",
                              cardId === el.id && partIds.includes(part.id)
                                ? "bg-accent text-accent-foreground"
                                : hoverId === part.id
                                  ? "bg-muted/60"
                                  : "hover:bg-muted/60",
                            )}
                            onPointerEnter={() => onHover(part.id)}
                            onPointerLeave={() => onHover(null)}
                            {...reorderProps(PART_DRAG, i, disabled, (from, to) =>
                              onReorderParts(el.id, from, to),
                            )}
                          >
                            <LayerLabel
                              name={label}
                              pressed={cardId === el.id && partIds.includes(part.id)}
                              disabled={disabled}
                              onSelect={(additive) => onSelectPart(el.id, part.id, additive)}
                              onRename={(name) => onPatchPart(el.id, part.id, { name })}
                            >
                              <LayerIcon kind={part.kind} />
                            </LayerLabel>
                            <ChromeToggles
                              name={label}
                              hidden={part.hidden}
                              locked={part.locked}
                              disabled={disabled}
                              onPatch={(patch) => onPatchPart(el.id, part.id, patch)}
                            />
                          </li>
                        );
                      })}
                  </ul>
                ) : null}
              </li>
            );
          })}
        </ul>
      </TabsContent>
      <TabsContent value="assets" className="min-h-0 overflow-y-auto px-2 pb-3">
        <p className="px-2 pt-1 pb-1.5 text-[11px] font-medium text-muted-foreground">
          On this menu
        </p>
        {onMenu.length === 0 ? (
          <p className="px-2 text-xs text-muted-foreground">Add products to the menu first.</p>
        ) : null}
        <ul className="grid gap-px">
          {onMenu.map((product) => (
            <li
              key={product.id}
              className="group flex h-8 items-center gap-1 rounded-md pr-1 text-xs hover:bg-muted/60"
            >
              <span
                draggable={!disabled}
                onDragStart={(event) => event.dataTransfer.setData(PRODUCT_DRAG, product.id)}
                className="flex min-w-0 flex-1 cursor-grab items-center gap-2 px-2"
                title="Drag onto the board"
              >
                <ProductMark image={product.image} />
                <span className="min-w-0 flex-1 truncate">{product.name}</span>
              </span>
              <Button
                variant="ghost"
                size="icon"
                className="size-6"
                disabled={disabled}
                aria-label={`Add ${product.name}`}
                onClick={() => onAddProduct(product.id)}
              >
                <Plus className="size-3.5" />
              </Button>
              <Button
                variant="ghost"
                size="icon"
                className="size-6"
                disabled={disabled}
                aria-label={`Edit ${product.name}`}
                onClick={() => onEditProduct(product.id)}
              >
                <Pencil className="size-3.5" />
              </Button>
            </li>
          ))}
        </ul>
        <p className="px-2 pt-4 pb-1.5 text-[11px] font-medium text-muted-foreground">Pictures</p>
        {library.length === 0 ? (
          <p className="px-2 text-xs text-muted-foreground">Upload pictures on the Content page.</p>
        ) : null}
        <div className="grid grid-cols-3 gap-1.5 px-1">
          {library.map((item) => (
            <button
              key={item.id}
              type="button"
              title={item.name}
              disabled={disabled || onAddPicture === null}
              onClick={() => onAddPicture?.(item.id)}
              className="aspect-square overflow-hidden rounded-md border bg-muted/40 enabled:hover:border-primary disabled:opacity-60"
            >
              <img src={item.image} alt={item.name} className="size-full object-cover" />
            </button>
          ))}
        </div>
      </TabsContent>
    </Tabs>
  );
}
