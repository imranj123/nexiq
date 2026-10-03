import {
  closestCenter,
  DndContext,
  KeyboardSensor,
  PointerSensor,
  useSensor,
  useSensors,
  type DragEndEvent,
} from "@dnd-kit/core";
import {
  arrayMove,
  SortableContext,
  sortableKeyboardCoordinates,
  useSortable,
  rectSortingStrategy,
} from "@dnd-kit/sortable";
import { CSS } from "@dnd-kit/utilities";
import { GripVertical, Pencil, Plus, Trash2, UtensilsCrossed } from "lucide-react";
import { useMemo, useState } from "react";
import { EmptyState } from "@/components/empty-state";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Switch } from "@/components/ui/switch";
import { Card, CardContent, CardHeader } from "@/components/ui/card";
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import { cn } from "@/lib/utils";
import {
  MENU_CARD_MIN_LARGE,
  MENU_CARD_MIN_SMALL,
  menuCardGridStyle,
  useMenuCardMinPx,
} from "./menu-card-density";
import type { DraftSection } from "./menu-sections-editor";
import { money } from "./menu-utils";
import type { Product } from "./queries";

export type CategoryFilter = "all" | number;

type FlatItem = {
  sectionIndex: number;
  itemIndex: number;
  productId: string;
  sortId: string;
};

function SortableMenuCard({
  id,
  edit,
  product,
  sectionLabel,
  compact,
  onEdit,
  onRemove,
  onToggleSoldOut,
  soldOutPending,
}: {
  id: string;
  edit: boolean;
  product?: Product;
  sectionLabel?: string;
  compact: boolean;
  onEdit: () => void;
  onRemove: () => void;
  onToggleSoldOut?: (product: Product, soldOut: boolean) => void;
  soldOutPending?: boolean;
}) {
  const { attributes, listeners, setNodeRef, transform, transition } = useSortable({ id });
  const style = { transform: CSS.Transform.toString(transform), transition };
  return (
    <Card ref={setNodeRef} style={style} className="overflow-hidden">
      <div className={cn("bg-muted/60", compact ? "aspect-[5/3]" : "aspect-[4/3]")} aria-hidden />
      <CardHeader className={cn("space-y-1 pb-0", compact ? "p-3" : "p-4")}>
        <div className="flex items-start justify-between gap-2">
          <div className="min-w-0">
            {sectionLabel ? (
              <p className="mb-0.5 truncate text-[10px] font-semibold tracking-wide text-muted-foreground uppercase">
                {sectionLabel}
              </p>
            ) : null}
            <span className="block font-medium leading-tight">
              {product?.name ?? "Missing item"}
            </span>
          </div>
          {edit && (
            <Button
              variant="ghost"
              size="icon"
              className="shrink-0"
              aria-label="Drag item"
              {...attributes}
              {...listeners}
            >
              <GripVertical className="size-4" />
            </Button>
          )}
        </div>
        {product ? (
          <p className="text-sm font-semibold text-foreground">
            {money(product.price_cents, product.currency)}
          </p>
        ) : null}
      </CardHeader>
      <CardContent className={cn("flex flex-col gap-2 pt-2", compact ? "p-3" : "p-4")}>
        <div className="flex flex-wrap items-center gap-2">
          {product?.sold_out ? <Badge variant="secondary">Sold out</Badge> : null}
          {product?.offer ? <Badge>{product.offer.label || "Offer"}</Badge> : null}
        </div>
        {edit && product && onToggleSoldOut ? (
          <div className="flex items-center justify-between gap-2 rounded-lg border bg-muted/30 px-2 py-1.5">
            <Label htmlFor={`sold-${product.id}`} className="text-xs font-normal">
              {product.sold_out ? "Sold out" : "Available"}
            </Label>
            <Switch
              id={`sold-${product.id}`}
              checked={product.sold_out === true}
              disabled={soldOutPending}
              aria-label={product.sold_out ? "Mark available" : "Mark sold out"}
              onCheckedChange={(checked) => onToggleSoldOut(product, checked)}
            />
          </div>
        ) : null}
        {edit && product ? (
          <>
            <Button variant="outline" size="sm" onClick={onEdit}>
              <Pencil className="size-3.5" /> Edit
            </Button>
            <Button variant="ghost" size="sm" onClick={onRemove}>
              Remove
            </Button>
          </>
        ) : null}
      </CardContent>
    </Card>
  );
}

function SectionOrderRow({
  id,
  name,
  edit,
  onName,
}: {
  id: string;
  name: string;
  edit: boolean;
  onName: (name: string) => void;
}) {
  const { attributes, listeners, setNodeRef, transform, transition } = useSortable({ id });
  const style = { transform: CSS.Transform.toString(transform), transition };
  return (
    <div
      ref={setNodeRef}
      style={style}
      className="flex items-center gap-2 rounded-lg border bg-card p-2"
    >
      {edit ? (
        <Button
          variant="ghost"
          size="icon"
          aria-label="Drag category"
          {...attributes}
          {...listeners}
        >
          <GripVertical className="size-4" />
        </Button>
      ) : null}
      <Input
        value={name}
        disabled={!edit}
        aria-label="Category name"
        onChange={(e) => onName(e.target.value)}
      />
    </div>
  );
}

export function MenuCardEditor({
  sections,
  edit,
  products,
  onChange,
  onEditProduct,
  onAddNewItem,
  onToggleSoldOut,
  soldOutPending,
}: {
  sections: DraftSection[];
  edit: boolean;
  products: Product[];
  onChange: (next: DraftSection[] | ((cur: DraftSection[]) => DraftSection[])) => void;
  onEditProduct: (product: Product) => void;
  onAddNewItem: (sectionIndex: number) => void;
  onToggleSoldOut?: (product: Product, soldOut: boolean) => void;
  soldOutPending?: boolean;
}) {
  const [active, setActive] = useState<CategoryFilter>("all");
  const [cardMinPx, setCardMinPx] = useMenuCardMinPx();
  const compact = cardMinPx <= 215;
  const sensors = useSensors(
    useSensor(PointerSensor),
    useSensor(KeyboardSensor, { coordinateGetter: sortableKeyboardCoordinates }),
  );

  const resolvedActive: CategoryFilter =
    typeof active === "number" && (active < 0 || active >= sections.length) ? "all" : active;

  const sectionIds = sections.map((_, i) => `menu-section-${i}`);

  const flatItems: FlatItem[] = useMemo(() => {
    const rows: FlatItem[] = [];
    sections.forEach((section, sectionIndex) => {
      section.items.forEach((item, itemIndex) => {
        rows.push({
          sectionIndex,
          itemIndex,
          productId: item.product_id,
          sortId: `card-${sectionIndex}-${itemIndex}`,
        });
      });
    });
    return rows;
  }, [sections]);

  const visibleFlat = useMemo(() => {
    if (resolvedActive === "all") return flatItems;
    return flatItems.filter((row) => row.sectionIndex === resolvedActive);
  }, [resolvedActive, flatItems]);

  const visibleSortIds = visibleFlat.map((row) => row.sortId);
  const activeSection = typeof resolvedActive === "number" ? sections[resolvedActive] : null;
  const addSectionIndex =
    typeof resolvedActive === "number" ? resolvedActive : sections.length > 0 ? 0 : 0;

  const onProductDragEnd = (event: DragEndEvent) => {
    const { active: dragActive, over } = event;
    if (!over || dragActive.id === over.id) return;
    const fromRow = visibleFlat.find((r) => r.sortId === String(dragActive.id));
    const toRow = visibleFlat.find((r) => r.sortId === String(over.id));
    if (!fromRow || !toRow) return;
    if (resolvedActive !== "all" && fromRow.sectionIndex !== toRow.sectionIndex) return;
    if (resolvedActive === "all" && fromRow.sectionIndex !== toRow.sectionIndex) return;
    const sectionIndex = fromRow.sectionIndex;
    onChange((cur) =>
      cur.map((s, i) => {
        if (i !== sectionIndex) return s;
        return { ...s, items: arrayMove(s.items, fromRow.itemIndex, toRow.itemIndex) };
      }),
    );
  };

  const onSectionDragEnd = (event: DragEndEvent) => {
    const { active: dragActive, over } = event;
    if (!over || dragActive.id === over.id) return;
    const from = sectionIds.indexOf(String(dragActive.id));
    const to = sectionIds.indexOf(String(over.id));
    if (from < 0 || to < 0) return;
    onChange((cur) => {
      const next = arrayMove(cur, from, to);
      setActive((prev) => {
        if (prev === "all") return prev;
        if (prev === from) return to;
        if (from < prev && to >= prev) return prev - 1;
        if (from > prev && to <= prev) return prev + 1;
        return prev;
      });
      return next;
    });
  };

  return (
    <div className="grid gap-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h2 className="text-lg font-semibold">Menu items</h2>
        <div className="flex flex-wrap gap-2">
          {edit && sections.length > 1 ? (
            <Dialog>
              <DialogTrigger asChild>
                <Button variant="outline" size="sm">
                  Reorder categories
                </Button>
              </DialogTrigger>
              <DialogContent className="max-w-md">
                <DialogHeader>
                  <DialogTitle>Category order</DialogTitle>
                </DialogHeader>
                <DndContext
                  sensors={sensors}
                  collisionDetection={closestCenter}
                  onDragEnd={onSectionDragEnd}
                >
                  <SortableContext items={sectionIds} strategy={rectSortingStrategy}>
                    <div className="grid gap-2">
                      {sections.map((section, index) => (
                        <SectionOrderRow
                          key={sectionIds[index]}
                          id={sectionIds[index]}
                          name={section.name}
                          edit={edit}
                          onName={(name) =>
                            onChange((cur) => cur.map((s, i) => (i === index ? { ...s, name } : s)))
                          }
                        />
                      ))}
                    </div>
                  </SortableContext>
                </DndContext>
              </DialogContent>
            </Dialog>
          ) : null}
          {edit && (
            <Button
              variant="outline"
              size="sm"
              onClick={() => {
                onChange([...sections, { name: "New section", items: [] }]);
                setActive(sections.length);
              }}
            >
              <Plus /> Add section
            </Button>
          )}
        </div>
      </div>

      {sections.length === 0 ? (
        <EmptyState
          icon={UtensilsCrossed}
          title="Your menu is empty"
          description="Import your menu from CSV or start adding items manually."
        />
      ) : (
        <>
          <div className="overflow-x-auto">
            <div
              role="tablist"
              aria-label="Menu categories"
              className="flex w-max max-w-full gap-1 pb-1"
            >
              <button
                type="button"
                role="tab"
                aria-selected={resolvedActive === "all"}
                className={cn(
                  "shrink-0 rounded-lg border px-3 py-1.5 text-xs font-semibold tracking-wide uppercase transition-colors",
                  resolvedActive === "all"
                    ? "border-primary bg-primary text-primary-foreground"
                    : "border-border bg-background hover:bg-muted/60",
                )}
                onClick={() => setActive("all")}
              >
                All
              </button>
              {sections.map((section, index) => (
                <button
                  key={sectionIds[index]}
                  type="button"
                  role="tab"
                  aria-selected={resolvedActive === index}
                  className={cn(
                    "max-w-[12rem] shrink-0 truncate rounded-lg border px-3 py-1.5 text-xs font-semibold tracking-wide uppercase transition-colors",
                    resolvedActive === index
                      ? "border-primary bg-primary text-primary-foreground"
                      : "border-border bg-background hover:bg-muted/60",
                  )}
                  onClick={() => setActive(index)}
                >
                  {section.name.trim() || "Section"}
                </button>
              ))}
            </div>
          </div>

          <div className="flex flex-wrap items-center gap-3 text-sm">
            <Label htmlFor="menu-card-size" className="shrink-0 text-muted-foreground">
              Card size
            </Label>
            <span className="text-xs text-muted-foreground">Small</span>
            <input
              id="menu-card-size"
              type="range"
              min={MENU_CARD_MIN_SMALL}
              max={MENU_CARD_MIN_LARGE}
              step={10}
              value={cardMinPx}
              className="h-1.5 w-36 max-w-[40vw] cursor-pointer accent-primary"
              aria-valuemin={MENU_CARD_MIN_SMALL}
              aria-valuemax={MENU_CARD_MIN_LARGE}
              aria-valuenow={cardMinPx}
              onChange={(e) => setCardMinPx(Number(e.target.value))}
            />
            <span className="text-xs text-muted-foreground">Large</span>
          </div>

          {typeof resolvedActive === "number" && activeSection ? (
            <div className="flex flex-wrap items-center gap-2 border-b pb-2">
              <Input
                value={activeSection.name}
                aria-label="Section name"
                disabled={!edit}
                className="max-w-md font-semibold"
                onChange={(e) =>
                  onChange((cur) =>
                    cur.map((s, i) =>
                      i === resolvedActive ? { ...s, name: e.target.value } : s,
                    ),
                  )
                }
              />
              {edit ? (
                <Button
                  variant="ghost"
                  size="icon"
                  aria-label="Remove section"
                  onClick={() => {
                    onChange((cur) => cur.filter((_, i) => i !== resolvedActive));
                    setActive("all");
                  }}
                >
                  <Trash2 />
                </Button>
              ) : null}
            </div>
          ) : null}

          <DndContext
            sensors={sensors}
            collisionDetection={closestCenter}
            onDragEnd={onProductDragEnd}
          >
            <SortableContext items={visibleSortIds} strategy={rectSortingStrategy}>
              <div
                className="grid gap-3"
                style={menuCardGridStyle(cardMinPx)}
                data-testid="menu-card-grid"
              >
                {visibleFlat.map((row) => {
                  const product = products.find((p) => p.id === row.productId);
                  const sectionLabel =
                    resolvedActive === "all"
                      ? sections[row.sectionIndex]?.name.trim() || "Section"
                      : undefined;
                  return (
                    <SortableMenuCard
                      key={row.sortId}
                      id={row.sortId}
                      edit={edit}
                      product={product}
                      sectionLabel={sectionLabel}
                      compact={compact}
                      onEdit={() => product && onEditProduct(product)}
                      onRemove={() =>
                        onChange((cur) =>
                          cur.map((s, i) =>
                            i === row.sectionIndex
                              ? { ...s, items: s.items.filter((_, j) => j !== row.itemIndex) }
                              : s,
                          ),
                        )
                      }
                      onToggleSoldOut={onToggleSoldOut}
                      soldOutPending={soldOutPending}
                    />
                  );
                })}
              </div>
            </SortableContext>
          </DndContext>

          {edit && sections.length > 0 ? (
            <div className="flex flex-wrap gap-2">
              <Button variant="outline" size="sm" onClick={() => onAddNewItem(addSectionIndex)}>
                <Plus /> Add item
              </Button>
              <Select
                value=""
                onValueChange={(productId) =>
                  onChange((cur) =>
                    cur.map((s, i) =>
                      i === addSectionIndex
                        ? { ...s, items: [...s.items, { product_id: productId }] }
                        : s,
                    ),
                  )
                }
              >
                <SelectTrigger className="w-[220px]">
                  <SelectValue placeholder="Add existing item" />
                </SelectTrigger>
                <SelectContent>
                  {products.map((p) => (
                    <SelectItem key={p.id} value={p.id}>
                      {p.name}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            </div>
          ) : null}
        </>
      )}
    </div>
  );
}
