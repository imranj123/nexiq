import { useState, type ReactNode } from "react";
import {
  AlignCenterHorizontal,
  AlignCenterVertical,
  AlignEndHorizontal,
  AlignEndVertical,
  AlignHorizontalSpaceAround,
  AlignStartHorizontal,
  AlignStartVertical,
  AlignVerticalSpaceAround,
  Ellipsis,
} from "lucide-react";
import { Button } from "@/components/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import { Textarea } from "@/components/ui/textarea";
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip";
import { cn } from "@/lib/utils";
import type { BoardElement, BoardProduct, CardLook, CardPart, LibraryPicture } from "./board-view";
import { findProduct } from "./board-data";
import { clamp, toPct, toPx } from "./board-metrics";
import { EMPTY_SHADOW, type LayerChrome } from "./chrome";
import { ColorField, NumberField } from "./number-field";
import { layerName, partName } from "./names";
import { MIN_SIZE, nextPoints, type AlignMode, type Arrange, type Box } from "./ops";
import { Shortcut } from "./toolbar";

export type BoardPatch = {
  photo?: CardLook["photo"];
  price?: CardLook["price"];
  name_style?: "plain" | "banner" | "upper";
  card?: "plain" | "filled" | "outline";
  columns?: number;
};

type Tab = "design" | "motion";

function Section({
  title,
  action,
  children,
}: {
  title: string;
  action?: ReactNode;
  children: ReactNode;
}) {
  return (
    <section className="grid gap-2 border-b px-3 py-3 last:border-b-0">
      <div className="flex h-5 items-center justify-between">
        <h3 className="text-[11px] font-semibold tracking-wide text-muted-foreground uppercase">
          {title}
        </h3>
        {action}
      </div>
      {children}
    </section>
  );
}

export function Choice({
  label,
  value,
  options,
  disabled,
  onChange,
}: {
  label: string;
  value: string;
  options: readonly (readonly [string, string])[];
  disabled: boolean;
  onChange: (value: string) => void;
}) {
  const cols =
    options.length % 3 === 0
      ? "grid-cols-3"
      : options.length % 2 === 0
        ? "grid-cols-2"
        : "grid-cols-3";
  return (
    <div className="grid gap-1">
      <p className="text-xs text-muted-foreground">{label}</p>
      <div role="radiogroup" aria-label={label} className={cn("grid gap-1", cols)}>
        {options.map(([id, name]) => (
          <button
            key={id}
            type="button"
            role="radio"
            aria-checked={value === id}
            title={name}
            disabled={disabled}
            onClick={() => onChange(id)}
            className={cn(
              "truncate rounded-md px-1 py-1 text-center text-xs",
              value === id
                ? "bg-accent text-accent-foreground"
                : "bg-muted/60 text-muted-foreground hover:bg-muted hover:text-foreground",
            )}
          >
            {name}
          </button>
        ))}
      </div>
    </div>
  );
}

const ALIGNS: [AlignMode, string, typeof AlignStartVertical][] = [
  ["left", "Align left", AlignStartVertical],
  ["center", "Align centre", AlignCenterVertical],
  ["right", "Align right", AlignEndVertical],
  ["top", "Align top", AlignStartHorizontal],
  ["middle", "Align middle", AlignCenterHorizontal],
  ["bottom", "Align bottom", AlignEndHorizontal],
];

function AlignRow({
  count,
  disabled,
  onAlign,
  onDistribute,
}: {
  count: number;
  disabled: boolean;
  onAlign: (mode: AlignMode) => void;
  onDistribute: (axis: "x" | "y") => void;
}) {
  return (
    <div className="flex items-center gap-0.5">
      {ALIGNS.map(([mode, label, Icon]) => (
        <Tooltip key={mode}>
          <TooltipTrigger asChild>
            <Button
              variant="ghost"
              size="icon"
              className="size-7"
              aria-label={label}
              disabled={disabled}
              onClick={() => onAlign(mode)}
            >
              <Icon className="size-4" />
            </Button>
          </TooltipTrigger>
          <TooltipContent>{count > 1 ? label : `${label} on the board`}</TooltipContent>
        </Tooltip>
      ))}
      {count >= 3 ? (
        <>
          <Button
            variant="ghost"
            size="icon"
            className="size-7"
            aria-label="Space evenly across"
            disabled={disabled}
            onClick={() => onDistribute("x")}
          >
            <AlignHorizontalSpaceAround className="size-4" />
          </Button>
          <Button
            variant="ghost"
            size="icon"
            className="size-7"
            aria-label="Space evenly down"
            disabled={disabled}
            onClick={() => onDistribute("y")}
          >
            <AlignVerticalSpaceAround className="size-4" />
          </Button>
        </>
      ) : null}
    </div>
  );
}

/** X, Y, W and H in stage pixels; the box is stored in percent. */
function Geometry({
  id,
  item,
  stage,
  disabled,
  onChange,
  onDone,
}: {
  id: string;
  item: Box;
  stage: { w: number; h: number };
  disabled: boolean;
  onChange: (patch: Partial<Box>, key: string) => void;
  onDone: () => void;
}) {
  const field = (key: "x" | "y" | "w" | "h") => {
    const span = key === "x" || key === "w" ? stage.w : stage.h;
    const pos = key === "x" || key === "y";
    const other = key === "x" ? item.w : key === "y" ? item.h : key === "w" ? item.x : item.y;
    const min = pos ? 0 : toPx(MIN_SIZE, span);
    const max = toPx(100 - (pos ? other : other), span);
    return (
      <NumberField
        key={key}
        id={`${id}-${key}`}
        label={key.toUpperCase()}
        title={
          pos
            ? `${key === "x" ? "Left" : "Top"}, TV pixels`
            : `${key === "w" ? "Width" : "Height"}, TV pixels`
        }
        value={toPx(item[key], span)}
        min={min}
        max={Math.max(min, max)}
        disabled={disabled}
        onChange={(v) =>
          onChange({ [key]: clamp(toPct(v, span), pos ? 0 : MIN_SIZE, 100) }, `${item.id}:${key}`)
        }
        onDone={onDone}
      />
    );
  };
  return <div className="grid grid-cols-2 gap-2">{(["x", "y", "w", "h"] as const).map(field)}</div>;
}

function ChromeFields({
  id,
  item,
  disabled,
  onChange,
  onDone,
}: {
  id: string;
  item: LayerChrome & { id: string };
  disabled: boolean;
  onChange: (patch: Record<string, unknown>, key: string) => void;
  onDone: () => void;
}) {
  return (
    <div className="grid gap-2">
      <Input
        id={`${id}-name`}
        value={item.name}
        placeholder="Layer name"
        disabled={disabled}
        className="h-8"
        onChange={(event) => onChange({ name: event.target.value.slice(0, 40) }, `${item.id}:name`)}
        onBlur={onDone}
      />
      <div className="grid grid-cols-2 gap-2">
        <NumberField
          id={`${id}-rot`}
          label="°"
          title="Rotation, degrees"
          value={item.rotation}
          min={-180}
          max={180}
          disabled={disabled}
          onChange={(rotation) => onChange({ rotation }, `${item.id}:rot`)}
          onDone={onDone}
        />
        <NumberField
          id={`${id}-op`}
          label="%"
          title="Opacity (0 is fully opaque)"
          value={item.opacity}
          min={0}
          max={100}
          disabled={disabled}
          onChange={(opacity) => onChange({ opacity }, `${item.id}:op`)}
          onDone={onDone}
        />
        <NumberField
          id={`${id}-rad`}
          label="R"
          title="Corner radius, TV pixels"
          value={item.radius}
          min={0}
          max={200}
          disabled={disabled}
          onChange={(radius) => onChange({ radius }, `${item.id}:rad`)}
          onDone={onDone}
        />
        <NumberField
          id={`${id}-sw`}
          label="S"
          title="Stroke width, TV pixels"
          value={item.stroke_width}
          min={0}
          max={40}
          disabled={disabled}
          onChange={(stroke_width) => onChange({ stroke_width }, `${item.id}:sw`)}
          onDone={onDone}
        />
      </div>
      <ColorField
        id={`${id}-stroke`}
        label="Stroke"
        value={item.stroke}
        fallback="#000000"
        disabled={disabled}
        onChange={(stroke) => onChange({ stroke }, `${item.id}:stroke`)}
        onReset={() => onChange({ stroke: "" }, `${item.id}:stroke`)}
      />
      <ColorField
        id={`${id}-fillto`}
        label="Fill to"
        value={item.fill_to}
        fallback="#ffffff"
        disabled={disabled}
        onChange={(fill_to) => onChange({ fill_to }, `${item.id}:fillto`)}
        onReset={() => onChange({ fill_to: "", fill_angle: 0 }, `${item.id}:fillto`)}
      />
      <div className="grid grid-cols-2 gap-2">
        <NumberField
          id={`${id}-ang`}
          label="∠"
          title="Gradient angle. 0 is left to right"
          value={item.fill_angle}
          min={0}
          max={360}
          disabled={disabled || !item.fill_to}
          onChange={(fill_angle) => onChange({ fill_angle }, `${item.id}:ang`)}
          onDone={onDone}
        />
        <NumberField
          id={`${id}-blur`}
          label="Blur"
          title="Shadow blur, TV pixels"
          value={item.shadow.blur}
          min={0}
          max={24}
          disabled={disabled}
          onChange={(blur) => onChange({ shadow: { ...item.shadow, blur } }, `${item.id}:blur`)}
          onDone={onDone}
        />
        <NumberField
          id={`${id}-sx`}
          label="SX"
          title="Shadow offset X, TV pixels"
          value={item.shadow.x}
          min={-80}
          max={80}
          disabled={disabled}
          onChange={(x) => onChange({ shadow: { ...item.shadow, x } }, `${item.id}:sx`)}
          onDone={onDone}
        />
        <NumberField
          id={`${id}-sy`}
          label="SY"
          title="Shadow offset Y, TV pixels"
          value={item.shadow.y}
          min={-80}
          max={80}
          disabled={disabled}
          onChange={(y) => onChange({ shadow: { ...item.shadow, y } }, `${item.id}:sy`)}
          onDone={onDone}
        />
      </div>
      <ColorField
        id={`${id}-shadow`}
        label="Shadow"
        value={item.shadow.color}
        fallback="#000000"
        disabled={disabled}
        onChange={(color) => onChange({ shadow: { ...item.shadow, color } }, `${item.id}:shadow`)}
        onReset={() => onChange({ shadow: { ...EMPTY_SHADOW } }, `${item.id}:shadow`)}
      />
      <Choice
        label="Weight"
        value={item.weight || "look"}
        disabled={disabled}
        options={[
          ["look", "Look"],
          ["regular", "Regular"],
          ["medium", "Medium"],
          ["bold", "Bold"],
        ]}
        onChange={(next) => onChange({ weight: next === "look" ? "" : next }, `${item.id}:weight`)}
      />
      <div className="flex gap-2">
        <Button
          type="button"
          variant={item.hidden ? "secondary" : "outline"}
          size="sm"
          disabled={disabled}
          onClick={() => onChange({ hidden: !item.hidden }, `${item.id}:hidden`)}
        >
          {item.hidden ? "Hidden" : "Visible"}
        </Button>
        <Button
          type="button"
          variant={item.locked ? "secondary" : "outline"}
          size="sm"
          disabled={disabled}
          onClick={() => onChange({ locked: !item.locked }, `${item.id}:locked`)}
        >
          {item.locked ? "Locked" : "Unlocked"}
        </Button>
      </div>
    </div>
  );
}

function colorHex(color: string) {
  return /^#[0-9A-Fa-f]{6}/.test(color) ? color.slice(0, 7) : "";
}

function colorAlpha(color: string) {
  if (!/^#[0-9A-Fa-f]{8}$/.test(color)) return 100;
  return Math.round((Number.parseInt(color.slice(7), 16) / 255) * 100);
}

function withAlpha(color: string, alpha: number) {
  const base = colorHex(color) || "#ffffff";
  if (alpha >= 100) return base;
  const byte = Math.round((clamp(alpha, 0, 100) / 100) * 255)
    .toString(16)
    .padStart(2, "0");
  return `${base}${byte}`;
}

function LayerMenu({
  disabled,
  showCode,
  onCode,
  onDuplicate,
  onArrange,
  onRemove,
}: {
  disabled: boolean;
  showCode: boolean;
  onCode: () => void;
  onDuplicate?: () => void;
  onArrange?: (how: Arrange) => void;
  onRemove?: () => void;
}) {
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button variant="ghost" size="icon" className="size-6" aria-label="More">
          <Ellipsis className="size-4" />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="w-56">
        <DropdownMenuItem onSelect={onCode}>
          {showCode ? "Hide code" : "Show code"}
        </DropdownMenuItem>
        {onDuplicate ? (
          <>
            <DropdownMenuSeparator />
            <DropdownMenuItem disabled={disabled} onSelect={onDuplicate}>
              Duplicate <Shortcut keys="Mod+D" />
            </DropdownMenuItem>
          </>
        ) : null}
        {onArrange ? (
          <>
            <DropdownMenuItem disabled={disabled} onSelect={() => onArrange("front")}>
              Bring to front <Shortcut keys="Mod+Shift+]" />
            </DropdownMenuItem>
            <DropdownMenuItem disabled={disabled} onSelect={() => onArrange("forward")}>
              Bring forward <Shortcut keys="Mod+]" />
            </DropdownMenuItem>
            <DropdownMenuItem disabled={disabled} onSelect={() => onArrange("backward")}>
              Send backward <Shortcut keys="Mod+[" />
            </DropdownMenuItem>
            <DropdownMenuItem disabled={disabled} onSelect={() => onArrange("back")}>
              Send to back <Shortcut keys="Mod+Shift+[" />
            </DropdownMenuItem>
          </>
        ) : null}
        {onRemove ? (
          <>
            <DropdownMenuSeparator />
            <DropdownMenuItem disabled={disabled} variant="destructive" onSelect={onRemove}>
              Delete <Shortcut keys="Delete" />
            </DropdownMenuItem>
          </>
        ) : null}
      </DropdownMenuContent>
    </DropdownMenu>
  );
}

/**
 * The right side. Nothing selected: the board's look. One layer: where it is,
 * what it shows and how it arrives. Several: align and space them.
 */
export function PropertiesPanel({
  mode,
  selected,
  card,
  parts,
  stage,
  products,
  library,
  cardLook,
  accent,
  ink,
  disabled,
  look,
  code,
  onPatch,
  onPatchPart,
  onBoardChange,
  onAlign,
  onDistribute,
  onArrange,
  onDuplicate,
  onRemove,
  onEditCard,
  onDone,
}: {
  mode: "board" | "card";
  selected: BoardElement[];
  card: BoardElement | null;
  parts: CardPart[];
  stage: { w: number; h: number };
  products: BoardProduct[];
  library: LibraryPicture[];
  cardLook: CardLook;
  accent: string;
  ink: string;
  disabled: boolean;
  look: ReactNode;
  code: ReactNode;
  onPatch: (id: string, patch: Partial<BoardElement>, key?: string) => void;
  onPatchPart: (id: string, patch: Partial<CardPart>, key?: string) => void;
  onBoardChange: (patch: BoardPatch) => void;
  onAlign: (mode: AlignMode) => void;
  onDistribute: (axis: "x" | "y") => void;
  onArrange: (how: Arrange) => void;
  onDuplicate: () => void;
  onRemove: () => void;
  onEditCard: (id: string) => void;
  onDone: () => void;
}) {
  const [tab, setTab] = useState<Tab>("design");
  const [showCode, setShowCode] = useState(false);
  const toggleCode = () => setShowCode((s) => !s);

  if (mode === "card" && card) {
    const part = parts.length === 1 ? parts[0] : undefined;
    if (parts.length > 1) {
      return (
        <div>
          <Section title={`${parts.length} parts`}>
            <AlignRow
              count={parts.length}
              disabled={disabled}
              onAlign={onAlign}
              onDistribute={onDistribute}
            />
            <Button variant="outline" size="sm" disabled={disabled} onClick={onRemove}>
              Delete
            </Button>
          </Section>
        </div>
      );
    }
    if (part) {
      return (
        <div>
          <Section
            title={partName(part, library)}
            action={
              <LayerMenu
                disabled={disabled}
                showCode={showCode}
                onCode={toggleCode}
                onDuplicate={onDuplicate}
                onArrange={onArrange}
                onRemove={onRemove}
              />
            }
          >
            <AlignRow count={1} disabled={disabled} onAlign={onAlign} onDistribute={onDistribute} />
            <Geometry
              id="part"
              item={part}
              stage={stage}
              disabled={disabled || part.locked}
              onChange={(patch, key) => onPatchPart(part.id, patch, key)}
              onDone={onDone}
            />
            <ChromeFields
              id="part"
              item={part}
              disabled={disabled}
              onChange={(patch, key) => onPatchPart(part.id, patch, key)}
              onDone={onDone}
            />
          </Section>
          {showCode ? (
            <Section title="Code">
              <JsonEditor
                key={part.id}
                value={part}
                disabled={disabled}
                onChange={(next) => onPatchPart(part.id, next as Partial<CardPart>)}
              />
            </Section>
          ) : (
            <PartLook
              part={part}
              library={library}
              ink={ink}
              disabled={disabled}
              onChange={(patch, key) => onPatchPart(part.id, patch, key)}
            />
          )}
        </div>
      );
    }
    return (
      <div>
        <Section title={card.kind === "products" ? "Template card" : "Product card"}>
          <p className="text-xs text-muted-foreground">
            {card.kind === "products"
              ? "This card is drawn for every product the layer shows. Add a shape, words or a picture from the toolbar."
              : "Add a shape, words or a picture from the toolbar. Double-click a shape to drag its points."}
          </p>
        </Section>
        {card.kind === "product" ? (
          <Section title="Size on the board">
            <Geometry
              id="card"
              item={card}
              stage={{ w: 1920, h: 1080 }}
              disabled={disabled}
              onChange={(patch, key) =>
                onPatch(card.id, { w: patch.w ?? card.w, h: patch.h ?? card.h }, key)
              }
              onDone={onDone}
            />
            <Button
              variant="outline"
              size="sm"
              disabled={disabled}
              onClick={() => onPatch(card.id, { w: 22, h: 46 })}
            >
              Portrait
            </Button>
          </Section>
        ) : null}
      </div>
    );
  }

  if (selected.length > 1) {
    return (
      <div>
        <Section
          title={`${selected.length} layers`}
          action={
            <LayerMenu
              disabled={disabled}
              showCode={false}
              onCode={() => undefined}
              onDuplicate={onDuplicate}
              onArrange={onArrange}
              onRemove={onRemove}
            />
          }
        >
          <AlignRow
            count={selected.length}
            disabled={disabled}
            onAlign={onAlign}
            onDistribute={onDistribute}
          />
        </Section>
      </div>
    );
  }

  const element = selected[0];
  if (!element) {
    return (
      <div>
        <Section
          title="Board"
          action={<LayerMenu disabled={disabled} showCode={showCode} onCode={toggleCode} />}
        >
          <p className="text-xs text-muted-foreground">
            1920 × 1080, as the TV draws it. Select a layer to change it.
          </p>
        </Section>
        <div className="px-3 py-3">{showCode ? code : look}</div>
      </div>
    );
  }

  return (
    <div>
      <div className="px-3 pt-3">
        <div
          role="tablist"
          aria-label="Layer"
          className="grid grid-cols-2 gap-1 rounded-lg bg-muted p-0.5"
        >
          {(["design", "motion"] as const).map((id) => (
            <button
              key={id}
              type="button"
              role="tab"
              aria-selected={tab === id}
              onClick={() => setTab(id)}
              className={cn(
                "rounded-md py-1 text-xs font-medium capitalize",
                tab === id ? "bg-background text-foreground shadow-sm" : "text-muted-foreground",
              )}
            >
              {id}
            </button>
          ))}
        </div>
      </div>
      <Section
        title={layerName(element, products)}
        action={
          <LayerMenu
            disabled={disabled}
            showCode={showCode}
            onCode={toggleCode}
            onDuplicate={onDuplicate}
            onArrange={onArrange}
            onRemove={onRemove}
          />
        }
      >
        <AlignRow count={1} disabled={disabled} onAlign={onAlign} onDistribute={onDistribute} />
        <Geometry
          id="layer"
          item={element}
          stage={stage}
          disabled={disabled || element.locked}
          onChange={(patch, key) => onPatch(element.id, patch, key)}
          onDone={onDone}
        />
        <ChromeFields
          id="layer"
          item={element}
          disabled={disabled}
          onChange={(patch, key) => onPatch(element.id, patch, key)}
          onDone={onDone}
        />
      </Section>
      {showCode ? (
        <Section title="Code">
          <JsonEditor
            key={element.id}
            value={element}
            disabled={disabled}
            onChange={(next) => onPatch(element.id, next as Partial<BoardElement>)}
          />
        </Section>
      ) : tab === "motion" ? (
        <LayerMotion
          element={element}
          disabled={disabled}
          onChange={(p, k) => onPatch(element.id, p, k)}
        />
      ) : (
        <LayerLook
          element={element}
          products={products}
          cardLook={cardLook}
          accent={accent}
          ink={ink}
          disabled={disabled}
          onChange={(p, k) => onPatch(element.id, p, k)}
          onBoardChange={onBoardChange}
          onEdit={() => onEditCard(element.id)}
        />
      )}
    </div>
  );
}

const SAME = ["same", "Same"] as const;

function LayerLook({
  element,
  products,
  cardLook,
  accent,
  ink,
  disabled,
  onChange,
  onBoardChange,
  onEdit,
}: {
  element: BoardElement;
  products: BoardProduct[];
  cardLook: CardLook;
  accent: string;
  ink: string;
  disabled: boolean;
  onChange: (patch: Partial<BoardElement>, key?: string) => void;
  onBoardChange: (patch: BoardPatch) => void;
  onEdit: () => void;
}) {
  const own = element.kind === "product";
  const menu = element.kind === "products";
  const categories = [...new Set(products.map((p) => (p.category ?? "").trim()).filter(Boolean))];
  const onMenu = products.filter(
    (p, i) => p.section !== undefined && products.findIndex((q) => q.id === p.id) === i,
  );
  const words = element.kind === "text" || element.kind === "badge" || element.kind === "bar";
  const photoOptions = [
    SAME,
    ["left", "Beside"],
    ["top", "Above"],
    ["wide", "Wide"],
    ["circle", "Round"],
    ["none", "None"],
    ["cutout", "Cutout"],
  ] as const;
  const photo = element.photo || "same";
  const cardsDrawn = own
    ? element.parts.length === 0
    : menu && element.parts.length === 0 && (element.photo || cardLook.photo) === "cutout";
  return (
    <>
      {words ? (
        <Section title="Text">
          <div className="grid gap-1">
            <Label htmlFor="layer-text" className="text-xs font-normal text-muted-foreground">
              Words
            </Label>
            <Input
              id="layer-text"
              className="h-8"
              value={element.text}
              disabled={disabled}
              onChange={(e) =>
                onChange({ text: e.target.value.slice(0, 120) }, `${element.id}:text`)
              }
            />
          </div>
          <NumberField
            id="layer-size"
            label="Aa"
            title="Size: the TV draws it at this × 1.2 px on a 1080 screen"
            value={element.size}
            min={0}
            max={120}
            disabled={disabled}
            onChange={(size) => onChange({ size }, `${element.id}:size`)}
          />
          {element.kind === "text" ? (
            <Choice
              label="Align"
              value={element.align || "start"}
              disabled={disabled}
              options={[
                ["start", "Left"],
                ["center", "Centre"],
              ]}
              onChange={(next) => {
                if (next === "start" || next === "center") onChange({ align: next });
              }}
            />
          ) : null}
        </Section>
      ) : null}
      {element.kind === "shape" || element.kind === "image" || element.kind === "line" ? (
        <Section
          title={element.kind === "line" ? "Line" : element.kind === "image" ? "Picture" : "Shape"}
        >
          {element.kind !== "line" ? (
            <Choice
              label="Outline"
              value={element.shape || "rect"}
              disabled={disabled}
              options={[
                ["rect", "Rectangle"],
                ["round", "Rounded"],
                ["circle", "Ellipse"],
              ]}
              onChange={(next) => {
                if (next === "rect" || next === "round" || next === "circle") {
                  onChange({ shape: next });
                }
              }}
            />
          ) : null}
          <ColorField
            id="layer-fill"
            label="Fill"
            value={element.color}
            fallback={accent}
            disabled={disabled}
            onChange={(color) => onChange({ color }, `${element.id}:fill`)}
            onReset={() => onChange({ color: "" })}
          />
        </Section>
      ) : null}
      {own ? (
        <Section title="Product">
          <Select
            value={element.product_id || undefined}
            disabled={disabled}
            onValueChange={(product_id) => onChange({ product_id })}
          >
            <SelectTrigger aria-label="Product" className="h-8 w-full">
              <SelectValue placeholder="Choose a product" />
            </SelectTrigger>
            <SelectContent>
              {onMenu.map((product) => (
                <SelectItem key={product.id} value={product.id}>
                  {product.name}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
          {element.product_id && !findProduct(products, element.product_id) ? (
            <p className="text-xs text-destructive">
              This product isn’t on the menu, so the screen shows “Product”. Add it to a section.
            </p>
          ) : null}
          <Button size="sm" disabled={disabled} onClick={onEdit}>
            {element.parts.length ? "Edit card" : "Design a card"}
          </Button>
          {element.parts.length ? (
            <p className="text-xs text-muted-foreground">This card is drawn from its parts.</p>
          ) : null}
        </Section>
      ) : null}
      {menu ? (
        <Section title="Products">
          <div className="grid gap-1">
            <span className="text-xs text-muted-foreground">Category</span>
            <Select
              value={element.category || "all"}
              disabled={disabled}
              onValueChange={(category) =>
                onChange({ category: category === "all" ? "" : category })
              }
            >
              <SelectTrigger aria-label="Category" className="h-8 w-full">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value="all">Whole menu</SelectItem>
                {categories.map((category) => (
                  <SelectItem key={category} value={category}>
                    {category}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          </div>
          <div className="grid grid-cols-2 gap-2">
            <NumberField
              id="layer-page-size"
              label="#"
              title="How many at once (0: all)"
              value={element.page_size}
              min={0}
              max={12}
              disabled={disabled}
              onChange={(page_size) => onChange({ page_size }, `${element.id}:page_size`)}
            />
            <NumberField
              id="layer-page-every"
              label="s"
              title="Seconds before the next page (0: never)"
              value={element.page_every}
              min={0}
              max={60}
              disabled={disabled}
              onChange={(page_every) => onChange({ page_every }, `${element.id}:page_every`)}
            />
          </div>
          <Choice
            label="Next page"
            value={element.page_enter || "fade"}
            disabled={disabled}
            options={[
              ["none", "Still"],
              ["fade", "Fade"],
              ["slide", "Slide"],
            ]}
            onChange={(next) => {
              if (next === "none" || next === "fade" || next === "slide") {
                onChange({ page_enter: next === "fade" ? "" : next });
              }
            }}
          />
          <Button variant="outline" size="sm" disabled={disabled} onClick={onEdit}>
            {element.parts.length ? "Edit the template card" : "Design a template card"}
          </Button>
        </Section>
      ) : null}
      {(own || menu) && element.parts.length === 0 ? (
        <Section title="Look">
          <Choice
            label="Picture"
            value={photo}
            disabled={disabled}
            options={photoOptions}
            onChange={(next) => {
              if (next === "same") onChange({ photo: "" });
              else if (photoOptions.some(([id]) => id === next))
                onChange({ photo: next as BoardElement["photo"] });
            }}
          />
          {cardsDrawn ? (
            <>
              <Choice
                label={own ? "Price" : "Price (every card on the board)"}
                value={own ? element.price || "same" : cardLook.price}
                disabled={disabled}
                options={[
                  ...(own ? [SAME] : []),
                  ["trailing", "Right"],
                  ["chip", "Chip"],
                  ["banner", "Bar"],
                  ["below", "Below"],
                ]}
                onChange={(next) => {
                  if (next === "same") return onChange({ price: "" });
                  if (
                    next !== "trailing" &&
                    next !== "chip" &&
                    next !== "banner" &&
                    next !== "below"
                  )
                    return;
                  if (own) onChange({ price: next });
                  else onBoardChange({ price: next });
                }}
              />
              <Choice
                label="Name"
                value={own ? element.name_style || "same" : cardLook.nameStyle}
                disabled={disabled}
                options={[
                  ...(own ? [SAME] : []),
                  ["plain", "Plain"],
                  ["banner", "Banner"],
                  ["upper", "Capitals"],
                ]}
                onChange={(next) => {
                  if (next === "same") return onChange({ name_style: "" });
                  if (next !== "plain" && next !== "banner" && next !== "upper") return;
                  if (own) onChange({ name_style: next });
                  else onBoardChange({ name_style: next });
                }}
              />
              <Choice
                label="Card"
                value={own ? element.card || "same" : cardLook.card}
                disabled={disabled}
                options={[
                  ...(own ? [SAME] : []),
                  ["plain", "None"],
                  ["filled", "Filled"],
                  ["outline", "Outline"],
                ]}
                onChange={(next) => {
                  if (next === "same") return onChange({ card: "" });
                  if (next !== "plain" && next !== "filled" && next !== "outline") return;
                  if (own) onChange({ card: next });
                  else onBoardChange({ card: next });
                }}
              />
            </>
          ) : null}
        </Section>
      ) : null}
      {words || menu ? (
        <Section title={menu ? "Names" : "Fill"}>
          <ColorField
            id="layer-color"
            label="Colour"
            value={element.color}
            fallback={element.kind === "text" || menu ? ink : accent}
            disabled={disabled}
            onChange={(color) => onChange({ color }, `${element.id}:color`)}
            onReset={() => onChange({ color: "" })}
          />
          {menu ? (
            <NumberField
              id="layer-size"
              label="Aa"
              title="Size: names and prices are 0.42 of it"
              value={element.size}
              min={0}
              max={120}
              disabled={disabled}
              onChange={(size) => onChange({ size }, `${element.id}:size`)}
            />
          ) : null}
        </Section>
      ) : null}
    </>
  );
}

function LayerMotion({
  element,
  disabled,
  onChange,
}: {
  element: BoardElement;
  disabled: boolean;
  onChange: (patch: Partial<BoardElement>, key?: string) => void;
}) {
  return (
    <Section title="Entrance">
      <Choice
        label="How it arrives"
        value={element.enter}
        disabled={disabled}
        options={[
          ["none", "Still"],
          ["fade", "Fade"],
          ["rise", "Rise"],
          ["pop", "Pop"],
        ]}
        onChange={(enter) => {
          if (enter === "none" || enter === "fade" || enter === "rise" || enter === "pop")
            onChange({ enter });
        }}
      />
      <div className="grid grid-cols-2 gap-2">
        <NumberField
          id="layer-delay"
          label="Wait"
          title="Wait, ms"
          value={element.delay}
          min={0}
          max={4000}
          step={50}
          disabled={disabled}
          onChange={(delay) => onChange({ delay }, `${element.id}:delay`)}
        />
        <NumberField
          id="layer-duration"
          label="Len"
          title="Length, ms (0 is the usual 700)"
          value={element.duration}
          min={0}
          max={4000}
          step={50}
          disabled={disabled}
          onChange={(duration) => onChange({ duration }, `${element.id}:duration`)}
        />
      </div>
      <Choice
        label="Easing"
        value={element.ease}
        disabled={disabled}
        options={[
          ["linear", "Linear"],
          ["ease", "Ease"],
          ["ease-out", "Ease out"],
        ]}
        onChange={(ease) => {
          if (ease === "linear" || ease === "ease" || ease === "ease-out") onChange({ ease });
        }}
      />
    </Section>
  );
}

function JsonEditor({
  value,
  disabled,
  onChange,
}: {
  value: { id: string };
  disabled: boolean;
  onChange: (next: object) => void;
}) {
  const [text, setText] = useState(() => JSON.stringify(value, null, 2));
  const [error, setError] = useState("");
  return (
    <div className="grid gap-2">
      <p className="text-xs text-muted-foreground">
        This layer, as the screen reads it. It is not a script.
      </p>
      <Textarea
        aria-label="Layer"
        value={text}
        disabled={disabled}
        spellCheck={false}
        className="min-h-80 font-mono text-xs"
        onChange={(e) => {
          const next = e.target.value;
          setText(next);
          try {
            const raw = JSON.parse(next) as { id?: string };
            if (!raw || typeof raw !== "object" || raw.id !== value.id) {
              setError("Keep this layer’s id.");
              return;
            }
            setError("");
            onChange(raw);
          } catch {
            setError("That is not JSON.");
          }
        }}
      />
      {error ? <p className="text-xs text-destructive">{error}</p> : null}
    </div>
  );
}

function PartLook({
  part,
  library,
  ink,
  disabled,
  onChange,
}: {
  part: CardPart;
  library: LibraryPicture[];
  ink: string;
  disabled: boolean;
  onChange: (patch: Partial<CardPart>, key?: string) => void;
}) {
  const picture = part.kind === "shape" || part.kind === "image";
  const points = part.points ?? [];
  const key = (field: string) => `${part.id}:${field}`;
  return (
    <>
      {part.kind === "shape" ? (
        <Section title="Shape">
          <Choice
            label="Corners"
            value={part.shape || "round"}
            disabled={disabled}
            options={[
              ["rect", "Square"],
              ["round", "Rounded"],
              ["circle", "Ellipse"],
            ]}
            onChange={(shape) => {
              if (shape === "rect" || shape === "round" || shape === "circle") onChange({ shape });
            }}
          />
          <div className="flex flex-wrap gap-2">
            <Button
              variant="outline"
              size="sm"
              disabled={disabled || points.length >= 8}
              onClick={() => onChange({ points: nextPoints(points) })}
            >
              {points.length >= 3 ? "Add point" : "Edit points"}
            </Button>
            {points.length >= 3 ? (
              <Button
                variant="outline"
                size="sm"
                disabled={disabled}
                onClick={() => onChange({ points: points.length > 3 ? points.slice(0, -1) : [] })}
              >
                {points.length > 3 ? "Remove point" : "Reset"}
              </Button>
            ) : null}
          </div>
          <p className="text-xs text-muted-foreground">
            Double-click the shape to drag its points. Nothing is clipped until you choose a
            picture.
          </p>
        </Section>
      ) : null}
      {part.kind === "text" ? (
        <Section title="Text">
          {part.field === "text" ? (
            <div className="grid gap-1">
              <Label htmlFor="part-text" className="text-xs font-normal text-muted-foreground">
                Words
              </Label>
              <Input
                id="part-text"
                className="h-8"
                value={part.text}
                disabled={disabled}
                onChange={(e) => onChange({ text: e.target.value.slice(0, 120) }, key("text"))}
              />
            </div>
          ) : (
            <p className="text-xs text-muted-foreground">
              Shows each product’s{" "}
              {part.field === "name" ? "name" : part.field === "price" ? "price" : "description"}.
            </p>
          )}
          <Choice
            label="Align"
            value={part.align || "start"}
            disabled={disabled}
            options={[
              ["start", "Start"],
              ["center", "Centre"],
            ]}
            onChange={(align) => {
              if (align === "start" || align === "center") onChange({ align });
            }}
          />
          <NumberField
            id="part-size"
            label="Aa"
            title="Largest size; the screen shrinks it to fit, between 8 and 32 px"
            value={part.size}
            min={0}
            max={120}
            disabled={disabled}
            onChange={(size) => onChange({ size }, key("size"))}
          />
        </Section>
      ) : null}
      {part.kind !== "image" ? (
        <Section title={part.kind === "text" ? "Colour" : "Fill"}>
          <ColorField
            id="part-color"
            label={part.kind === "text" ? "Colour" : "Fill"}
            value={part.color}
            fallback={part.kind === "text" ? ink : "#ffffff"}
            disabled={disabled}
            onChange={(color) =>
              onChange({ color: withAlpha(color, colorAlpha(part.color)) }, key("color"))
            }
            onReset={part.kind === "text" ? () => onChange({ color: "" }) : undefined}
          />
          {part.kind === "shape" ? (
            <>
              <NumberField
                id="part-alpha"
                label="%"
                title="Opacity of the fill"
                value={colorAlpha(part.color)}
                min={0}
                max={100}
                disabled={disabled}
                onChange={(alpha) =>
                  onChange({ color: withAlpha(part.color || "#ffffff", alpha) }, key("alpha"))
                }
              />
              <Choice
                label="Fade"
                value={part.fade || "none"}
                disabled={disabled}
                options={[
                  ["none", "None"],
                  ["top", "Top"],
                  ["right", "Right"],
                  ["bottom", "Bottom"],
                  ["left", "Left"],
                ]}
                onChange={(fade) => {
                  if (fade === "none") onChange({ fade: "" });
                  if (fade === "top" || fade === "right" || fade === "bottom" || fade === "left")
                    onChange({ fade, angle: 0 });
                }}
              />
              <NumberField
                id="part-angle"
                label="°"
                title="Gradient angle"
                value={part.angle}
                min={0}
                max={360}
                disabled={disabled}
                onChange={(angle) => onChange({ angle, fade: "" }, key("angle"))}
              />
              <ColorField
                id="part-end"
                label="Second colour"
                value={part.end}
                fallback="#000000"
                disabled={disabled}
                onChange={(end) => onChange({ end }, key("end"))}
                onReset={() => onChange({ end: "" })}
              />
              <p className="text-xs text-muted-foreground">
                Without a second colour the fill fades out. With one it’s a gradient at the angle,
                or from the side you picked.
              </p>
            </>
          ) : null}
        </Section>
      ) : null}
      {picture ? (
        <Section title="Picture">
          {part.kind === "shape" ? (
            <Choice
              label="Inside the shape"
              value={part.source || "none"}
              disabled={disabled}
              options={[
                ["none", "None"],
                ["product", "Product"],
                ["media", "Library"],
              ]}
              onChange={(source) => {
                if (source === "none") onChange({ source: "", media_id: "" });
                if (source === "product" || source === "media") onChange({ source });
              }}
            />
          ) : null}
          {part.source === "media" || part.kind === "image" ? (
            library.length ? (
              <Select
                value={part.media_id || undefined}
                disabled={disabled}
                onValueChange={(media_id) => onChange({ media_id, source: "media" })}
              >
                <SelectTrigger aria-label="Picture" className="h-8 w-full">
                  <SelectValue placeholder="Choose a picture" />
                </SelectTrigger>
                <SelectContent>
                  {library.map((item) => (
                    <SelectItem key={item.id} value={item.id}>
                      {item.name}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            ) : (
              <p className="text-xs text-muted-foreground">
                Upload pictures on the Content page, then pick one here.
              </p>
            )
          ) : null}
          <Choice
            label="Fit"
            value={part.fit || "cover"}
            disabled={disabled}
            options={[
              ["cover", "Fill"],
              ["contain", "Fit"],
            ]}
            onChange={(fit) => {
              if (fit === "cover" || fit === "contain") onChange({ fit });
            }}
          />
        </Section>
      ) : null}
    </>
  );
}
