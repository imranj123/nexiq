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
import { EmptyState } from "@/components/empty-state";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import type { DraftSection } from "./menu-sections-editor";
import { money } from "./menu-utils";
import type { Product } from "./queries";

function SortableSectionBlock({
  id,
  section,
  edit,
  products,
  onName,
  onRemoveSection,
  onEditProduct,
  onRemoveItem,
  onAddExisting,
  onAddNewItem,
  onReorderItems,
}: {
  id: string;
  section: DraftSection;
  edit: boolean;
  products: Product[];
  onName: (name: string) => void;
  onRemoveSection: () => void;
  onEditProduct: (product: Product) => void;
  onRemoveItem: (itemIndex: number) => void;
  onAddExisting: (productId: string) => void;
  onAddNewItem: () => void;
  onReorderItems: (from: number, to: number) => void;
}) {
  const { attributes, listeners, setNodeRef, transform, transition } = useSortable({ id });
  const style = { transform: CSS.Transform.toString(transform), transition };
  const itemIds = section.items.map((_, i) => `${id}-card-${i}`);

  return (
    <section ref={setNodeRef} style={style} className="grid gap-3">
      <div className="flex flex-wrap items-center gap-2 border-b pb-2">
        {edit && (
          <Button variant="ghost" size="icon" aria-label="Drag section" {...attributes} {...listeners}>
            <GripVertical />
          </Button>
        )}
        <Input
          value={section.name}
          aria-label="Section name"
          disabled={!edit}
          className="max-w-md font-semibold"
          onChange={(e) => onName(e.target.value)}
        />
        {edit && (
          <Button variant="ghost" size="icon" aria-label="Remove section" onClick={onRemoveSection}>
            <Trash2 />
          </Button>
        )}
      </div>
      <DndContext
        collisionDetection={closestCenter}
        onDragEnd={(event: DragEndEvent) => {
          const { active, over } = event;
          if (!over || active.id === over.id) return;
          const from = itemIds.indexOf(String(active.id));
          const to = itemIds.indexOf(String(over.id));
          if (from >= 0 && to >= 0) onReorderItems(from, to);
        }}
      >
        <SortableContext items={itemIds} strategy={rectSortingStrategy}>
          <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
            {section.items.map((item, itemIndex) => {
              const product = products.find((p) => p.id === item.product_id);
              return (
                <SortableMenuCard
                  key={itemIds[itemIndex]}
                  id={itemIds[itemIndex]}
                  edit={edit}
                  product={product}
                  onEdit={() => product && onEditProduct(product)}
                  onRemove={() => onRemoveItem(itemIndex)}
                />
              );
            })}
          </div>
        </SortableContext>
      </DndContext>
      {edit && (
        <div className="flex flex-wrap gap-2">
          <Button variant="outline" size="sm" onClick={onAddNewItem}>
            <Plus /> Add item
          </Button>
          <Select value="" onValueChange={onAddExisting}>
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
      )}
    </section>
  );
}

function SortableMenuCard({
  id,
  edit,
  product,
  onEdit,
  onRemove,
}: {
  id: string;
  edit: boolean;
  product?: Product;
  onEdit: () => void;
  onRemove: () => void;
}) {
  const { attributes, listeners, setNodeRef, transform, transition } = useSortable({ id });
  const style = { transform: CSS.Transform.toString(transform), transition };
  return (
    <Card ref={setNodeRef} style={style} className="overflow-hidden">
      <div className="aspect-[4/3] bg-muted/60" aria-hidden />
      <CardHeader className="space-y-1 p-4 pb-0">
        <div className="flex items-start justify-between gap-2">
          <span className="font-medium leading-tight">{product?.name ?? "Missing item"}</span>
          {edit && (
            <Button variant="ghost" size="icon" className="shrink-0" aria-label="Drag item" {...attributes} {...listeners}>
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
      <CardContent className="flex flex-wrap items-center gap-2 p-4 pt-2">
        {product?.sold_out ? <Badge variant="secondary">Sold out</Badge> : null}
        {product?.offer ? <Badge>{product.offer.label || "Offer"}</Badge> : null}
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

export function MenuCardEditor({
  sections,
  edit,
  products,
  onChange,
  onEditProduct,
  onAddNewItem,
}: {
  sections: DraftSection[];
  edit: boolean;
  products: Product[];
  onChange: (next: DraftSection[] | ((cur: DraftSection[]) => DraftSection[])) => void;
  onEditProduct: (product: Product) => void;
  onAddNewItem: (sectionIndex: number) => void;
}) {
  const sensors = useSensors(
    useSensor(PointerSensor),
    useSensor(KeyboardSensor, { coordinateGetter: sortableKeyboardCoordinates }),
  );
  const sectionIds = sections.map((_, i) => `menu-section-${i}`);

  return (
    <div className="grid gap-8">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h2 className="text-lg font-semibold">Menu items</h2>
        {edit && (
          <Button
            variant="outline"
            size="sm"
            onClick={() => onChange([...sections, { name: "New section", items: [] }])}
          >
            <Plus /> Add section
          </Button>
        )}
      </div>
      {sections.length === 0 ? (
        <EmptyState
          icon={UtensilsCrossed}
          title="Your menu is empty"
          description="Import your menu from CSV or start adding items manually."
        />
      ) : null}
      <DndContext
        sensors={sensors}
        collisionDetection={closestCenter}
        onDragEnd={(event: DragEndEvent) => {
          const { active, over } = event;
          if (!over || active.id === over.id) return;
          const from = sectionIds.indexOf(String(active.id));
          const to = sectionIds.indexOf(String(over.id));
          if (from < 0 || to < 0) return;
          onChange((cur) => arrayMove(cur, from, to));
        }}
      >
        <SortableContext items={sectionIds} strategy={rectSortingStrategy}>
          {sections.map((section, index) => (
            <SortableSectionBlock
              key={sectionIds[index]}
              id={sectionIds[index]}
              section={section}
              edit={edit}
              products={products}
              onName={(name) => onChange((cur) => cur.map((s, i) => (i === index ? { ...s, name } : s)))}
              onRemoveSection={() => onChange((cur) => cur.filter((_, i) => i !== index))}
              onEditProduct={onEditProduct}
              onRemoveItem={(itemIndex) =>
                onChange((cur) =>
                  cur.map((s, i) =>
                    i === index ? { ...s, items: s.items.filter((_, j) => j !== itemIndex) } : s,
                  ),
                )
              }
              onAddExisting={(productId) =>
                onChange((cur) =>
                  cur.map((s, i) =>
                    i === index ? { ...s, items: [...s.items, { product_id: productId }] } : s,
                  ),
                )
              }
              onAddNewItem={() => onAddNewItem(index)}
              onReorderItems={(from, to) =>
                onChange((cur) =>
                  cur.map((s, i) => (i === index ? { ...s, items: arrayMove(s.items, from, to) } : s)),
                )
              }
            />
          ))}
        </SortableContext>
      </DndContext>
    </div>
  );
}
