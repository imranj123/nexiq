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
  verticalListSortingStrategy,
} from "@dnd-kit/sortable";
import { CSS } from "@dnd-kit/utilities";
import { GripVertical, Plus, Trash2 } from "lucide-react";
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
import type { Product } from "./queries";

export type DraftSection = { name: string; items: { product_id: string }[] };

function SortableSection({
  id,
  section,
  edit,
  products,
  onName,
  onRemoveSection,
  onRemoveItem,
  onAddProduct,
  onReorderItems,
}: {
  id: string;
  section: DraftSection;
  edit: boolean;
  products: Product[];
  onName: (name: string) => void;
  onRemoveSection: () => void;
  onRemoveItem: (itemIndex: number) => void;
  onAddProduct: (productId: string) => void;
  onReorderItems: (from: number, to: number) => void;
}) {
  const { attributes, listeners, setNodeRef, transform, transition } = useSortable({ id });
  const style = { transform: CSS.Transform.toString(transform), transition };
  const itemIds = section.items.map((_, i) => `${id}-item-${i}`);

  return (
    <Card ref={setNodeRef} style={style}>
      <CardHeader className="flex-row items-center justify-between gap-3 space-y-0">
        {edit && (
          <Button
            variant="ghost"
            size="icon"
            aria-label="Drag section"
            {...attributes}
            {...listeners}
          >
            <GripVertical />
          </Button>
        )}
        <Input
          value={section.name}
          aria-label="Section name"
          disabled={!edit}
          onChange={(e) => onName(e.target.value)}
        />
        {edit && (
          <Button variant="ghost" size="icon" aria-label="Remove section" onClick={onRemoveSection}>
            <Trash2 />
          </Button>
        )}
      </CardHeader>
      <CardContent className="grid gap-2">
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
          <SortableContext items={itemIds} strategy={verticalListSortingStrategy}>
            {section.items.map((item, itemIndex) => (
              <SortableRow
                key={itemIds[itemIndex]}
                id={itemIds[itemIndex]}
                edit={edit}
                label={products.find((p) => p.id === item.product_id)?.name ?? item.product_id}
                onRemove={() => onRemoveItem(itemIndex)}
              />
            ))}
          </SortableContext>
        </DndContext>
        {edit && (
          <Select value="" onValueChange={onAddProduct}>
            <SelectTrigger className="w-full">
              <SelectValue placeholder="Add a product" />
            </SelectTrigger>
            <SelectContent>
              {products.map((p) => (
                <SelectItem key={p.id} value={p.id}>
                  {p.name}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        )}
      </CardContent>
    </Card>
  );
}

function SortableRow({
  id,
  edit,
  label,
  onRemove,
}: {
  id: string;
  edit: boolean;
  label: string;
  onRemove: () => void;
}) {
  const { attributes, listeners, setNodeRef, transform, transition } = useSortable({ id });
  const style = { transform: CSS.Transform.toString(transform), transition };
  return (
    <div ref={setNodeRef} style={style} className="flex items-center justify-between gap-3 text-sm">
      {edit && (
        <Button
          variant="ghost"
          size="icon"
          aria-label="Drag product"
          {...attributes}
          {...listeners}
        >
          <GripVertical className="size-4" />
        </Button>
      )}
      <span className="flex-1">{label}</span>
      {edit && (
        <Button variant="ghost" size="sm" onClick={onRemove}>
          Remove
        </Button>
      )}
    </div>
  );
}

export function MenuSectionsEditor({
  sections,
  edit,
  products,
  onChange,
}: {
  sections: DraftSection[];
  edit: boolean;
  products: Product[];
  onChange: (next: DraftSection[] | ((cur: DraftSection[]) => DraftSection[])) => void;
}) {
  const sensors = useSensors(
    useSensor(PointerSensor),
    useSensor(KeyboardSensor, { coordinateGetter: sortableKeyboardCoordinates }),
  );
  const sectionIds = sections.map((_, i) => `section-${i}`);

  return (
    <div className="grid gap-4">
      <div className="flex items-center justify-between">
        <span className="font-medium">Products</span>
        {edit && (
          <Button
            variant="outline"
            size="sm"
            onClick={() => onChange([...sections, { name: "Section", items: [] }])}
          >
            <Plus /> Section
          </Button>
        )}
      </div>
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
        <SortableContext items={sectionIds} strategy={verticalListSortingStrategy}>
          {sections.map((section, index) => (
            <SortableSection
              key={sectionIds[index]}
              id={sectionIds[index]}
              section={section}
              edit={edit}
              products={products}
              onName={(name) =>
                onChange((cur) => cur.map((s, i) => (i === index ? { ...s, name } : s)))
              }
              onRemoveSection={() => onChange((cur) => cur.filter((_, i) => i !== index))}
              onRemoveItem={(itemIndex) =>
                onChange((cur) =>
                  cur.map((s, i) =>
                    i === index ? { ...s, items: s.items.filter((_, j) => j !== itemIndex) } : s,
                  ),
                )
              }
              onAddProduct={(productId) =>
                onChange((cur) =>
                  cur.map((s, i) =>
                    i === index ? { ...s, items: [...s.items, { product_id: productId }] } : s,
                  ),
                )
              }
              onReorderItems={(from, to) =>
                onChange((cur) =>
                  cur.map((s, i) =>
                    i === index ? { ...s, items: arrayMove(s.items, from, to) } : s,
                  ),
                )
              }
            />
          ))}
        </SortableContext>
      </DndContext>
    </div>
  );
}
