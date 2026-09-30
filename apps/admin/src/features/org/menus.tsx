import type { ColumnDef } from "@tanstack/react-table";
import { CheckCheck, Monitor, Plus, Trash2, UtensilsCrossed } from "lucide-react";
import { Link } from "react-router-dom";
import { useMemo, useRef, useState, type FormEvent, type ReactNode } from "react";
import { useBlocker, useNavigate, useParams } from "react-router-dom";
import { ApiError, client, unwrap } from "@/api/client";
import { useConflict } from "@/api/conflict";
import { ConfirmDialog } from "@/components/confirm-dialog";
import { DataTable } from "@/components/data-table";
import { EmptyState } from "@/components/empty-state";
import { NotFound } from "@/components/errors";
import { PageHeader } from "@/components/page-header";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Checkbox } from "@/components/ui/checkbox";
import {
  Dialog,
  DialogContent,
  DialogFooter,
  DialogHeader,
  DialogTitle,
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
import { Skeleton } from "@/components/ui/skeleton";
import { Switch } from "@/components/ui/switch";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { ToggleGroup, ToggleGroupItem } from "@/components/ui/toggle-group";
import { Textarea } from "@/components/ui/textarea";
import { can } from "@/lib/permissions";
import { useMe } from "@/lib/session";
import { type BoardElement, MenuCanvas, PieceInspector } from "./menu-canvas";
import { MenuCsvImportCard } from "./menu-csv-import";
import { MenuSectionsEditor, type DraftSection } from "./menu-sections-editor";
import { PublishState } from "./publish-state";
import {
  byVersion,
  ok,
  publishable,
  useMedia,
  useMenu,
  useMenus,
  useProducts,
  useShopify,
  useWrite,
  type Menu,
  type Product,
} from "./queries";

function money(cents: number, currency: string) {
  try {
    return new Intl.NumberFormat(undefined, { style: "currency", currency }).format(cents / 100);
  } catch {
    return `${(cents / 100).toFixed(2)} ${currency}`;
  }
}

function toCents(text: string) {
  const n = Number(text);
  if (!Number.isFinite(n) || n < 0) return 0;
  return Math.round(n * 100);
}

function fromCents(cents?: number | null) {
  if (cents == null) return "";
  return (cents / 100).toFixed(2);
}

type Preset = "list" | "deals" | "columns" | "cards";
type Photo = "left" | "top" | "circle" | "wide" | "none";
type PriceStyle = "trailing" | "chip" | "banner" | "below";
type NameStyle = "plain" | "banner" | "upper";
type CardStyle = "plain" | "filled" | "outline";
type Radius = "sharp" | "soft" | "round";
type Density = "compact" | "regular" | "roomy";
type SectionStyle = "text" | "bar" | "pill" | "none";
type Align = "start" | "center";
type Weight = "" | "regular" | "medium" | "bold";

type DraftStyle = {
  preset: Preset;
  background: string;
  accent: string;
  ink: string;
  muted: string;
  card_color: string;
  columns: number;
  photo: Photo;
  price: PriceStyle;
  name_style: NameStyle;
  card: CardStyle;
  radius: Radius;
  density: Density;
  section: SectionStyle;
  align: Align;
  weight: Weight;
  pad: number;
  gap: number;
  name_size: number;
  price_size: number;
  body_size: number;
  tracking: number;
  show_photos: boolean;
  show_description: boolean;
  show_nutrition: boolean;
  elements: BoardElement[];
};

const PRESET_PRODUCT: Record<
  Preset,
  Pick<
    DraftStyle,
    | "photo"
    | "price"
    | "name_style"
    | "card"
    | "radius"
    | "density"
    | "section"
    | "align"
    | "columns"
  >
> = {
  list: {
    photo: "left",
    price: "trailing",
    name_style: "plain",
    card: "plain",
    radius: "soft",
    density: "regular",
    section: "text",
    align: "start",
    columns: 1,
  },
  deals: {
    photo: "top",
    price: "chip",
    name_style: "plain",
    card: "plain",
    radius: "soft",
    density: "regular",
    section: "none",
    align: "start",
    columns: 3,
  },
  columns: {
    photo: "left",
    price: "trailing",
    name_style: "plain",
    card: "plain",
    radius: "sharp",
    density: "compact",
    section: "bar",
    align: "start",
    columns: 2,
  },
  cards: {
    photo: "top",
    price: "below",
    name_style: "banner",
    card: "plain",
    radius: "soft",
    density: "regular",
    section: "none",
    align: "center",
    columns: 3,
  },
};

const PRESETS: { id: Preset; label: string; note: string }[] = [
  { id: "list", label: "List", note: "Photo beside the name, price on the right." },
  { id: "deals", label: "Deals", note: "Photo on top, price in a chip." },
  { id: "columns", label: "Columns", note: "A coloured bar for each section." },
  { id: "cards", label: "Cards", note: "Photo on top, the name on a banner." },
];

function pieceId() {
  return `el_${Math.random().toString(16).slice(2, 10)}`;
}

function newPiece(kind: BoardElement["kind"], index: number): BoardElement {
  return {
    id: pieceId(),
    kind,
    x: kind === "bar" ? 0 : 8,
    y: 8 + index * 6,
    w: kind === "products" ? 80 : kind === "bar" ? 100 : 40,
    h: kind === "products" ? 40 : 12,
    text:
      kind === "text" ? "Heading" : kind === "badge" ? "Offer" : kind === "bar" ? "SECTION" : "",
    size: kind === "text" ? 48 : 28,
    color: "",
    enter: kind === "badge" ? "pop" : "rise",
    delay: index * 120,
  };
}

function posterBoard(): BoardElement[] {
  return [
    {
      ...newPiece("text", 0),
      x: 6,
      y: 6,
      w: 70,
      h: 22,
      text: "Today's menu",
      size: 64,
      enter: "rise",
      delay: 0,
    },
    {
      ...newPiece("badge", 1),
      x: 6,
      y: 30,
      w: 28,
      h: 10,
      text: "Offer",
      size: 28,
      enter: "pop",
      delay: 200,
    },
    { ...newPiece("products", 2), x: 6, y: 44, w: 88, h: 50, size: 32, enter: "fade", delay: 350 },
  ];
}

function boardLayout(): BoardElement[] {
  return [
    {
      ...newPiece("bar", 0),
      x: 0,
      y: 0,
      w: 100,
      h: 12,
      text: "MENU",
      size: 36,
      enter: "fade",
      delay: 0,
    },
    { ...newPiece("products", 1), x: 4, y: 16, w: 92, h: 80, size: 28, enter: "rise", delay: 180 },
  ];
}

function asPreset(value: string | undefined): Preset {
  return value === "deals" || value === "columns" || value === "cards" ? value : "list";
}

function draftStyle(style: Menu["style"] | undefined): DraftStyle {
  const preset = asPreset(style?.preset);
  const base = PRESET_PRODUCT[preset];
  return {
    preset,
    background: style?.background ?? "",
    accent: style?.accent ?? "",
    ink: style?.ink ?? "",
    muted: style?.muted ?? "",
    card_color: style?.card_color ?? "",
    columns: style?.columns || base.columns,
    photo: style?.photo ?? base.photo,
    price: style?.price ?? base.price,
    name_style: style?.name_style ?? base.name_style,
    card: style?.card ?? base.card,
    radius: style?.radius ?? base.radius,
    density: style?.density ?? base.density,
    section: style?.section ?? base.section,
    align: style?.align ?? base.align,
    weight:
      style?.weight === "regular" || style?.weight === "medium" || style?.weight === "bold"
        ? style.weight
        : "",
    pad: style?.pad ?? 0,
    gap: style?.gap ?? 0,
    name_size: style?.name_size ?? 0,
    price_size: style?.price_size ?? 0,
    body_size: style?.body_size ?? 0,
    tracking: style?.tracking ?? 0,
    show_photos: style?.show_photos ?? true,
    show_description: style?.show_description ?? true,
    show_nutrition: style?.show_nutrition ?? true,
    elements: boardElements(style),
  };
}

function boardElements(style: Menu["style"] | undefined): BoardElement[] {
  const raw = (style as { elements?: unknown } | undefined)?.elements;
  if (!Array.isArray(raw)) return [];
  const kinds = new Set(["text", "products", "badge", "bar"]);
  const enters = new Set(["none", "fade", "rise", "pop"]);
  const out: BoardElement[] = [];
  for (const item of raw) {
    if (!item || typeof item !== "object") continue;
    const el = item as Record<string, unknown>;
    const kind = el.kind;
    if (typeof el.id !== "string" || typeof kind !== "string" || !kinds.has(kind)) continue;
    const enter = typeof el.enter === "string" && enters.has(el.enter) ? el.enter : "none";
    out.push({
      id: el.id,
      kind: kind as BoardElement["kind"],
      x: num(el.x, 0, 100, 0),
      y: num(el.y, 0, 100, 0),
      w: num(el.w, 4, 100, 20),
      h: num(el.h, 4, 100, 12),
      text: typeof el.text === "string" ? el.text.slice(0, 120) : "",
      size: num(el.size, 0, 120, 28),
      color: typeof el.color === "string" && /^#[0-9A-Fa-f]{6}$/.test(el.color) ? el.color : "",
      enter: enter as BoardElement["enter"],
      delay: num(el.delay, 0, 4000, 0),
    });
  }
  return out.slice(0, 24);
}

function num(value: unknown, min: number, max: number, fallback: number) {
  const n = typeof value === "number" ? value : Number(value);
  if (!Number.isFinite(n)) return fallback;
  return Math.min(max, Math.max(min, Math.round(n)));
}

/** The stylesheet the Style tab edits. 0 means the look decides. */
function styleSheet(style: DraftStyle) {
  return {
    preset: style.preset,
    background: style.background,
    accent: style.accent,
    ink: style.ink,
    muted: style.muted,
    card_color: style.card_color,
    columns: style.columns,
    photo: style.photo,
    price: style.price,
    name_style: style.name_style,
    card: style.card,
    radius: style.radius,
    density: style.density,
    section: style.section,
    align: style.align,
    weight: style.weight,
    pad: style.pad,
    gap: style.gap,
    name_size: style.name_size,
    price_size: style.price_size,
    body_size: style.body_size,
    tracking: style.tracking,
    show_photos: style.show_photos,
    show_description: style.show_description,
    show_nutrition: style.show_nutrition,
    elements: style.elements,
  };
}

const STYLE_KEYS = new Set(Object.keys(styleSheet(draftStyle(undefined))));

function readStyle(text: string): DraftStyle | string {
  let raw: unknown;
  try {
    raw = JSON.parse(text);
  } catch {
    return "That is not JSON.";
  }
  if (!raw || typeof raw !== "object" || Array.isArray(raw))
    return "The style has to be an object.";
  const value = raw as Record<string, unknown>;
  for (const key of Object.keys(value)) {
    if (!STYLE_KEYS.has(key)) return `“${key}” is not part of the board.`;
  }
  const presetText = value.preset === undefined ? "list" : String(value.preset);
  if (
    presetText !== "list" &&
    presetText !== "deals" &&
    presetText !== "columns" &&
    presetText !== "cards"
  ) {
    return "preset is list, deals, columns, or cards.";
  }
  const base = draftStyle({ preset: presetText });
  const photo = choice(value.photo, ["left", "top", "circle", "wide", "none"], base.photo, "photo");
  const price = choice(value.price, ["trailing", "chip", "banner", "below"], base.price, "price");
  const nameStyle = choice(
    value.name_style,
    ["plain", "banner", "upper"],
    base.name_style,
    "name_style",
  );
  const card = choice(value.card, ["plain", "filled", "outline"], base.card, "card");
  const radius = choice(value.radius, ["sharp", "soft", "round"], base.radius, "radius");
  const density = choice(value.density, ["compact", "regular", "roomy"], base.density, "density");
  const section = choice(value.section, ["text", "bar", "pill", "none"], base.section, "section");
  const align = choice(value.align, ["start", "center"], base.align, "align");
  const weight = choice(value.weight, ["", "regular", "medium", "bold"], base.weight, "weight");
  for (const item of [photo, price, nameStyle, card, radius, density, section, align, weight]) {
    if (typeof item === "string" && item.startsWith("“")) return item;
  }
  const columns = intIn(value.columns, 1, 3, "columns", base.columns);
  const pad = intIn(value.pad, 0, 120, "pad", 0);
  const gap = intIn(value.gap, 0, 80, "gap", 0);
  const nameSize = intIn(value.name_size, 0, 96, "name_size", 0);
  const priceSize = intIn(value.price_size, 0, 96, "price_size", 0);
  const bodySize = intIn(value.body_size, 0, 48, "body_size", 0);
  const tracking = intIn(value.tracking, -4, 16, "tracking", 0);
  const sizes = [columns, pad, gap, nameSize, priceSize, bodySize, tracking];
  const bad = sizes.find((item) => typeof item === "string");
  if (typeof bad === "string") return bad;
  for (const key of ["background", "accent", "ink", "muted", "card_color"] as const) {
    const color = value[key];
    if (
      color !== undefined &&
      color !== "" &&
      (typeof color !== "string" || !/^#[0-9A-Fa-f]{6}$/.test(color))
    ) {
      return `${key} is a colour, #RRGGBB.`;
    }
  }
  const flag = (key: "show_photos" | "show_description" | "show_nutrition", fallback: boolean) => {
    const item = value[key];
    if (item === undefined) return fallback;
    return typeof item === "boolean" ? item : null;
  };
  const photos = flag("show_photos", base.show_photos);
  const description = flag("show_description", base.show_description);
  const nutrition = flag("show_nutrition", base.show_nutrition);
  if (photos === null || description === null || nutrition === null)
    return "Show fields are true or false.";
  const elements = readElements(value.elements);
  if (typeof elements === "string") return elements;
  return {
    ...base,
    preset: presetText,
    background: typeof value.background === "string" ? value.background : "",
    accent: typeof value.accent === "string" ? value.accent : "",
    ink: typeof value.ink === "string" ? value.ink : "",
    muted: typeof value.muted === "string" ? value.muted : "",
    card_color: typeof value.card_color === "string" ? value.card_color : "",
    columns: columns as number,
    photo: photo as Photo,
    price: price as PriceStyle,
    name_style: nameStyle as NameStyle,
    card: card as CardStyle,
    radius: radius as Radius,
    density: density as Density,
    section: section as SectionStyle,
    align: align as Align,
    weight: weight as Weight,
    pad: pad as number,
    gap: gap as number,
    name_size: nameSize as number,
    price_size: priceSize as number,
    body_size: bodySize as number,
    tracking: tracking as number,
    show_photos: photos,
    show_description: description,
    show_nutrition: nutrition,
    elements,
  };
}

function readElements(raw: unknown): BoardElement[] | string {
  if (raw === undefined) return [];
  if (!Array.isArray(raw)) return "elements is a list of pieces.";
  if (raw.length > 24) return "A board has at most 24 pieces.";
  const parsed = boardElements({ elements: raw } as Menu["style"]);
  if (parsed.length !== raw.length) return "A piece is missing an id or a kind.";
  return parsed;
}

function choice<T extends string>(
  value: unknown,
  allowed: T[],
  fallback: T,
  name: string,
): T | string {
  if (value === undefined || value === "") return fallback;
  if (typeof value === "string" && (allowed as string[]).includes(value)) return value as T;
  return `“${name}” is not one of ${allowed.filter(Boolean).join(", ")}.`;
}

function intIn(
  value: unknown,
  min: number,
  max: number,
  name: string,
  fallback: number,
): number | string {
  if (value === undefined || value === "") return fallback;
  if (typeof value !== "number" || !Number.isInteger(value) || value < min || value > max) {
    return `${name} is a whole number from ${min} to ${max}.`;
  }
  return value;
}

function ProductDialog({
  product,
  products,
  open,
  onOpenChange,
}: {
  product?: Product;
  products: Product[];
  open: boolean;
  onOpenChange: (open: boolean) => void;
}) {
  const media = useMedia();
  const [name, setName] = useState(product?.name ?? "");
  const [description, setDescription] = useState(product?.description ?? "");
  const [price, setPrice] = useState(fromCents(product?.price_cents ?? 0));
  const [compare, setCompare] = useState(fromCents(product?.compare_at_cents));
  const [currency, setCurrency] = useState(product?.currency ?? "GBP");
  const [soldOut, setSoldOut] = useState(product?.sold_out ?? false);
  const [calories, setCalories] = useState(product?.calories?.toString() ?? "");
  const [allergens, setAllergens] = useState((product?.allergens ?? []).join(", "));
  const [mediaId, setMediaId] = useState(product?.media_id ?? "none");
  const [motionId, setMotionId] = useState(product?.motion_id ?? "none");
  const [offerLabel, setOfferLabel] = useState(product?.offer?.label ?? "");
  const [offerKind, setOfferKind] = useState<"percent" | "amount">(
    product?.offer?.kind ?? "percent",
  );
  const [offerAmount, setOfferAmount] = useState(
    product?.offer
      ? product.offer.kind === "amount"
        ? fromCents(product.offer.amount)
        : String(product.offer.amount)
      : "",
  );
  const [upsells, setUpsells] = useState<string[]>(product?.upsell_ids ?? []);

  const save = useWrite(async () => {
    const allergenList = allergens
      .split(",")
      .map((s) => s.trim())
      .filter(Boolean);
    const shared = {
      name: name.trim(),
      description: description.trim(),
      price_cents: toCents(price),
      currency: currency.trim().toUpperCase() || "GBP",
      sold_out: soldOut,
      allergens: allergenList,
    };
    const saved = product
      ? await unwrap(
          client.PATCH("/v1/products/{id}", {
            ...byVersion(product),
            body: {
              ...shared,
              compare_at_cents: compare.trim() ? toCents(compare) : null,
              calories: calories.trim() ? Number(calories) : null,
              media_id: mediaId === "none" ? null : mediaId,
              motion_id: motionId === "none" ? null : motionId,
            },
          }),
        )
      : await unwrap(
          client.POST("/v1/products", {
            body: {
              ...shared,
              compare_at_cents: compare.trim() ? toCents(compare) : undefined,
              calories: calories.trim() ? Number(calories) : undefined,
              media_id: mediaId === "none" ? undefined : mediaId,
              motion_id: motionId === "none" ? undefined : motionId,
            },
          }),
        );
    const amount =
      offerKind === "amount" ? toCents(offerAmount) : Math.round(Number(offerAmount) || 0);
    if (offerAmount.trim() && amount > 0) {
      await unwrap(
        client.PUT("/v1/products/{id}/offer", {
          params: { path: { id: saved.id } },
          body: { label: offerLabel.trim(), kind: offerKind, amount },
        }),
      );
    } else if (product?.offer) {
      await unwrap(
        client.DELETE("/v1/products/{id}/offer", { params: { path: { id: saved.id } } }),
      );
    }
    await unwrap(
      client.PUT("/v1/products/{id}/upsell", {
        params: { path: { id: saved.id } },
        body: { product_ids: upsells.filter((id) => id !== saved.id) },
      }),
    );
    return saved;
  }, [ok.products, ok.menus]);

  const submit = (e: FormEvent) => {
    e.preventDefault();
    save.mutate(undefined, { onSuccess: () => onOpenChange(false) });
  };
  const library = (media.data ?? []).filter(
    (m) => m.status === "ready" || m.status === "processing",
  );
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="max-h-[90vh] overflow-y-auto sm:max-w-lg">
        <form className="grid gap-4" onSubmit={submit}>
          <DialogHeader>
            <DialogTitle>{product ? "Edit product" : "New product"}</DialogTitle>
          </DialogHeader>
          <div className="grid gap-2">
            <Label htmlFor="product-name">Name</Label>
            <Input
              id="product-name"
              value={name}
              onChange={(e) => setName(e.target.value)}
              required
              maxLength={200}
            />
          </div>
          <div className="grid gap-2">
            <Label htmlFor="product-description">Description</Label>
            <Textarea
              id="product-description"
              value={description}
              onChange={(e) => setDescription(e.target.value)}
              maxLength={4000}
            />
          </div>
          <div className="grid grid-cols-3 gap-3">
            <div className="grid gap-2">
              <Label htmlFor="product-price">Price</Label>
              <Input
                id="product-price"
                inputMode="decimal"
                value={price}
                onChange={(e) => setPrice(e.target.value)}
                required
              />
            </div>
            <div className="grid gap-2">
              <Label htmlFor="product-compare">Compare at</Label>
              <Input
                id="product-compare"
                inputMode="decimal"
                value={compare}
                onChange={(e) => setCompare(e.target.value)}
              />
            </div>
            <div className="grid gap-2">
              <Label htmlFor="product-currency">Currency</Label>
              <Input
                id="product-currency"
                value={currency}
                onChange={(e) => setCurrency(e.target.value)}
                maxLength={3}
              />
            </div>
          </div>
          <div className="grid grid-cols-2 gap-3">
            <div className="grid gap-2">
              <Label htmlFor="product-calories">Calories</Label>
              <Input
                id="product-calories"
                inputMode="numeric"
                value={calories}
                onChange={(e) => setCalories(e.target.value)}
              />
            </div>
            <div className="grid gap-2">
              <Label htmlFor="product-allergens">Allergens</Label>
              <Input
                id="product-allergens"
                value={allergens}
                onChange={(e) => setAllergens(e.target.value)}
                placeholder="gluten, milk"
              />
            </div>
          </div>
          <div className="grid grid-cols-2 gap-3">
            <div className="grid gap-2">
              <Label>Photo or video</Label>
              <Select value={mediaId} onValueChange={setMediaId}>
                <SelectTrigger className="w-full">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value="none">None</SelectItem>
                  {library.map((m) => (
                    <SelectItem key={m.id} value={m.id}>
                      {m.name}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            </div>
            <div className="grid gap-2">
              <Label>Motion</Label>
              <Select value={motionId} onValueChange={setMotionId}>
                <SelectTrigger className="w-full">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value="none">None</SelectItem>
                  {library.map((m) => (
                    <SelectItem key={m.id} value={m.id}>
                      {m.name}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            </div>
          </div>
          <div className="flex items-center gap-2 text-sm">
            <Checkbox
              id="product-sold-out"
              checked={soldOut}
              onCheckedChange={(v) => setSoldOut(v === true)}
            />
            <Label htmlFor="product-sold-out">Sold out</Label>
          </div>
          <div className="grid grid-cols-3 gap-3">
            <div className="grid gap-2">
              <Label htmlFor="offer-label">Offer</Label>
              <Input
                id="offer-label"
                value={offerLabel}
                onChange={(e) => setOfferLabel(e.target.value)}
                placeholder="Lunch"
              />
            </div>
            <div className="grid gap-2">
              <Label>Kind</Label>
              <Select
                value={offerKind}
                onValueChange={(v) => setOfferKind(v as "percent" | "amount")}
              >
                <SelectTrigger className="w-full">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value="percent">Percent</SelectItem>
                  <SelectItem value="amount">Amount</SelectItem>
                </SelectContent>
              </Select>
            </div>
            <div className="grid gap-2">
              <Label htmlFor="offer-amount">{offerKind === "percent" ? "Percent" : "Amount"}</Label>
              <Input
                id="offer-amount"
                inputMode="decimal"
                value={offerAmount}
                onChange={(e) => setOfferAmount(e.target.value)}
              />
            </div>
          </div>
          <div className="grid gap-2">
            <Label>Suggest beside it</Label>
            <Select
              value=""
              onValueChange={(id) => setUpsells((cur) => (cur.includes(id) ? cur : [...cur, id]))}
            >
              <SelectTrigger className="w-full">
                <SelectValue placeholder="Add a product" />
              </SelectTrigger>
              <SelectContent>
                {products
                  .filter((p) => p.id !== product?.id)
                  .map((p) => (
                    <SelectItem key={p.id} value={p.id}>
                      {p.name}
                    </SelectItem>
                  ))}
              </SelectContent>
            </Select>
            <div className="flex flex-wrap gap-2">
              {upsells.map((id) => (
                <Button
                  key={id}
                  type="button"
                  variant="outline"
                  size="sm"
                  onClick={() => setUpsells((cur) => cur.filter((x) => x !== id))}
                >
                  {products.find((p) => p.id === id)?.name ?? id}
                </Button>
              ))}
            </div>
          </div>
          {save.error ? (
            <p className="text-sm text-destructive">
              {save.error instanceof Error ? save.error.message : "Couldn't save"}
            </p>
          ) : null}
          <DialogFooter>
            <Button type="submit" disabled={save.isPending}>
              {product ? "Save" : "Create"}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}

function ShopifyCard() {
  const shop = useShopify();
  if (shop.isPending) return null;
  return <ShopifyForm initialDomain={shop.data?.domain ?? ""} connected={!!shop.data?.connected} />;
}

function ShopifyForm({ initialDomain, connected }: { initialDomain: string; connected: boolean }) {
  const [domain, setDomain] = useState(initialDomain);
  const [token, setToken] = useState("");
  const connect = useWrite(
    () =>
      unwrap(
        client.PUT("/v1/catalog/shopify", { body: { domain: domain.trim(), token: token.trim() } }),
      ),
    [ok.shopify],
    "Shopify connected",
  );
  const sync = useWrite(
    () => unwrap(client.POST("/v1/catalog/shopify/sync")),
    [ok.products, ok.menus, ok.shopify],
    "Products pulled",
  );
  return (
    <Card>
      <CardHeader>
        <CardTitle>Shopify</CardTitle>
        <CardDescription>
          Pull products from a shop, or add them here by hand. The token stays on the server.
        </CardDescription>
      </CardHeader>
      <CardContent className="grid gap-3 sm:grid-cols-[1fr_1fr_auto_auto]">
        <Input
          value={domain}
          onChange={(e) => setDomain(e.target.value)}
          placeholder="acme.myshopify.com"
        />
        <Input
          value={token}
          onChange={(e) => setToken(e.target.value)}
          placeholder="Admin API token"
          type="password"
          autoComplete="off"
        />
        <Button
          type="button"
          variant="outline"
          disabled={connect.isPending || !domain.trim() || !token.trim()}
          onClick={() => connect.mutate()}
        >
          Connect
        </Button>
        <Button type="button" disabled={!connected || sync.isPending} onClick={() => sync.mutate()}>
          Pull products
        </Button>
      </CardContent>
    </Card>
  );
}

function ProductSoldOutCell({ product, enabled }: { product: Product; enabled: boolean }) {
  const toggle = useWrite(
    (soldOut: boolean) =>
      unwrap(
        client.PATCH("/v1/products/{id}", {
          ...byVersion(product),
          body: { sold_out: soldOut },
        }),
      ),
    [ok.products, ok.menus],
  );
  return (
    <Switch
      checked={product.sold_out}
      disabled={!enabled || toggle.isPending}
      aria-label={`${product.name} sold out`}
      onCheckedChange={(checked) => toggle.mutate(checked)}
    />
  );
}

export function MenuPage() {
  const navigate = useNavigate();
  const { data: me } = useMe();
  const edit = can(me, "editor");
  const products = useProducts();
  const menus = useMenus();
  const [editing, setEditing] = useState<Product | "new" | null>(null);
  const [creating, setCreating] = useState(false);
  const [menuName, setMenuName] = useState("");
  const createMenu = useWrite(
    (name: string) => unwrap(client.POST("/v1/menus", { body: { name } })),
    [ok.menus],
  );
  const productColumns = useMemo<ColumnDef<Product, unknown>[]>(
    () => [
      {
        accessorKey: "name",
        header: "Product",
        cell: ({ row }) => <span className="font-medium">{row.original.name}</span>,
      },
      {
        id: "price",
        header: "Price",
        accessorFn: (p) => p.price_cents,
        cell: ({ row }) => money(row.original.price_cents, row.original.currency),
      },
      {
        id: "sold_out",
        header: "Sold out",
        cell: ({ row }) => (
          <ProductSoldOutCell product={row.original} enabled={!!edit} />
        ),
      },
      {
        id: "state",
        header: "State",
        cell: ({ row }) => (
          <span className="flex gap-2">
            {row.original.sold_out ? <Badge variant="secondary">Sold out</Badge> : null}
            {row.original.offer ? <Badge>{row.original.offer.label || "Offer"}</Badge> : null}
          </span>
        ),
      },
    ],
    [],
  );
  const menuColumns = useMemo<ColumnDef<Menu, unknown>[]>(
    () => [
      {
        accessorKey: "name",
        header: "Menu",
        cell: ({ row }) => <span className="font-medium">{row.original.name}</span>,
      },
      {
        accessorKey: "status",
        header: "Screens",
        cell: ({ row }) =>
          row.original.status === "published"
            ? row.original.has_unpublished_changes
              ? "Published, with edits"
              : "Published"
            : "Draft",
      },
    ],
    [],
  );
  return (
    <div className="grid gap-6">
      <PageHeader
        title="Menu"
        description="Products, the boards screens show, and where those products come from."
      />
      <Tabs defaultValue="products">
        <TabsList>
          <TabsTrigger value="products">Products</TabsTrigger>
          <TabsTrigger value="menus">Menus</TabsTrigger>
          <TabsTrigger value="import">Import</TabsTrigger>
        </TabsList>
        <TabsContent value="products" className="grid gap-4">
          {edit && (
            <div className="flex justify-end">
              <Button onClick={() => setEditing("new")}>
                <Plus /> New product
              </Button>
            </div>
          )}
          <DataTable
            aria-label="Products"
            columns={productColumns}
            data={products.data}
            loading={products.isPending}
            searchPlaceholder="Search products"
            onRowClick={edit ? (p) => setEditing(p) : undefined}
            empty={
              <EmptyState
                icon={UtensilsCrossed}
                title="No products yet"
                description="Add one by hand, or pull them from Shopify."
              />
            }
          />
        </TabsContent>
        <TabsContent value="menus" className="grid gap-4">
          {edit && (
            <div className="flex justify-end">
              <Button onClick={() => setCreating(true)}>
                <Plus /> New menu
              </Button>
            </div>
          )}
          <DataTable
            aria-label="Menus"
            columns={menuColumns}
            data={menus.data}
            loading={menus.isPending}
            searchPlaceholder="Search menus"
            onRowClick={(m) => navigate(`/menu/${m.id}`)}
            empty={
              <EmptyState
                icon={UtensilsCrossed}
                title="No menus yet"
                description="A menu arranges products into sections a layout zone can show."
              />
            }
          />
        </TabsContent>
        <TabsContent value="import" className="grid gap-4">
          {edit ? (
            <>
              <MenuCsvImportCard />
              <ShopifyCard />
            </>
          ) : (
            <p className="text-sm text-muted-foreground">Editors can import products.</p>
          )}
        </TabsContent>
      </Tabs>
      <Dialog
        open={creating}
        onOpenChange={(open) => {
          setCreating(open);
          if (!open) setMenuName("");
        }}
      >
        <DialogContent>
          <form
            className="grid gap-4"
            onSubmit={(e) => {
              e.preventDefault();
              if (!menuName.trim()) return;
              createMenu.mutate(menuName.trim(), {
                onSuccess: (m) => navigate(`/menu/${m.id}`),
              });
            }}
          >
            <DialogHeader>
              <DialogTitle>New menu</DialogTitle>
            </DialogHeader>
            <div className="grid gap-2">
              <Label htmlFor="new-menu-name">Name</Label>
              <Input
                id="new-menu-name"
                value={menuName}
                onChange={(e) => setMenuName(e.target.value)}
                maxLength={200}
                required
              />
            </div>
            <DialogFooter>
              <Button type="submit" disabled={createMenu.isPending || !menuName.trim()}>
                Create
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>
      {editing && (
        <ProductDialog
          key={editing === "new" ? "new" : editing.id}
          product={editing === "new" ? undefined : editing}
          products={products.data ?? []}
          open
          onOpenChange={(o) => !o && setEditing(null)}
        />
      )}
    </div>
  );
}

export function MenuEditorPage() {
  const { id = "" } = useParams();
  const { generation } = useConflict();
  const menu = useMenu(id);
  if (menu.isPending) return <Skeleton className="h-96" />;
  if (menu.error instanceof ApiError && menu.error.status === 404) return <NotFound />;
  if (!menu.data) return null;
  return <MenuEditor key={`${menu.data.id}:${generation}`} menu={menu.data} />;
}

function MenuEditor({ menu: board }: { menu: Menu }) {
  const navigate = useNavigate();
  const { data: me } = useMe();
  const edit = can(me, "editor");
  const publisher = can(me, "publisher");
  const products = useProducts();
  const [name, setName] = useState(board.name);
  const [style, setStyle] = useState<DraftStyle>(() => draftStyle(board.style));
  const [sections, setSections] = useState<DraftSection[]>(
    board.sections.map((s) => ({
      name: s.name,
      items: s.items.map((it) => ({ product_id: it.product_id })),
    })),
  );
  const [selectedId, setSelectedId] = useState<string | null>(null);
  const [dirty, setDirty] = useState(false);
  const [deleting, setDeleting] = useState(false);
  const version = useRef(board.version);
  const selected = style.elements.find((el) => el.id === selectedId) ?? null;
  const blocker = useBlocker(
    ({ currentLocation, nextLocation }) =>
      dirty && currentLocation.pathname !== nextLocation.pathname,
  );
  const place = (elements: BoardElement[], selectId?: string | null) => {
    setStyle((cur) => ({ ...cur, elements }));
    setSelectedId(selectId === undefined ? (elements[0]?.id ?? null) : selectId);
    setDirty(true);
  };
  const addPiece = (kind: BoardElement["kind"]) => {
    const piece = newPiece(kind, style.elements.length);
    place([...style.elements, piece], piece.id);
  };
  const changeStyle = (next: DraftStyle) => {
    setStyle(next);
    setDirty(true);
  };

  const persist = async () => {
    const saved = await unwrap(
      client.PATCH("/v1/menus/{id}", {
        ...byVersion({ id: board.id, version: version.current }),
        body: {
          name: name.trim(),
          style: {
            preset: style.preset,
            background: style.background || undefined,
            accent: style.accent || undefined,
            ink: style.ink || undefined,
            muted: style.muted || undefined,
            card_color: style.card_color || undefined,
            columns: style.columns || undefined,
            photo: style.photo,
            price: style.price,
            name_style: style.name_style,
            card: style.card,
            radius: style.radius,
            density: style.density,
            section: style.section,
            align: style.align,
            weight: style.weight || undefined,
            pad: style.pad || undefined,
            gap: style.gap || undefined,
            name_size: style.name_size || undefined,
            price_size: style.price_size || undefined,
            body_size: style.body_size || undefined,
            tracking: style.tracking || undefined,
            show_photos: style.show_photos,
            show_description: style.show_description,
            show_nutrition: style.show_nutrition,
            ...(style.elements.length ? { elements: style.elements } : {}),
          },
          sections: sections.map((s) => ({
            name: s.name.trim() || "Section",
            items: s.items.map((it) => ({ product_id: it.product_id })),
          })),
        },
      }),
    );
    version.current = saved.version;
    return saved;
  };
  const invalidate = [ok.menus, ok.menu(board.id)];
  const save = useWrite(persist, invalidate, "Saved");
  const publishMenu = useWrite(
    async () => {
      if (dirty) await persist();
      return unwrap(
        client.POST(
          "/v1/menus/{id}/publish",
          byVersion({ id: board.id, version: version.current }),
        ),
      );
    },
    invalidate,
    "Published; screens showing it update now",
  );
  const remove = useWrite(
    () =>
      unwrap(
        client.DELETE("/v1/menus/{id}", byVersion({ id: board.id, version: version.current })),
      ),
    [ok.menus],
    "Deleted",
  );
  const saved = { onSuccess: () => setDirty(false) };

  const editSections = (next: DraftSection[] | ((cur: DraftSection[]) => DraftSection[])) => {
    setSections(next);
    setDirty(true);
  };

  return (
    <>
      <PageHeader
        title={
          <span className="flex flex-wrap items-center gap-3">
            {name || board.name}
            <PublishState item={board} dirty={dirty} />
          </span>
        }
        description={
          style.elements.length
            ? "Drag a piece to move it, its corner to resize. Arrow keys nudge."
            : "The list the screen draws. Poster or Board turns it into a free layout."
        }
        actions={
          <>
            {publisher && (
              <Button variant="outline" asChild>
                <Link to={`/menu/${board.id}/screens`}>
                  <Monitor /> Show on screens
                </Link>
              </Button>
            )}
            {edit && (
              <>
              <Button
                variant="outline"
                size="icon"
                aria-label="Delete menu"
                onClick={() => setDeleting(true)}
              >
                <Trash2 />
              </Button>
              <Button
                variant="outline"
                onClick={() => save.mutate(undefined, saved)}
                disabled={save.isPending || !dirty}
              >
                Save
              </Button>
              {publisher && (
                <Button
                  onClick={() => publishMenu.mutate(undefined, saved)}
                  disabled={publishMenu.isPending || !publishable(board, dirty)}
                >
                  <CheckCheck /> Publish
                </Button>
              )}
              </>
            )}
          </>
        }
      />
      <div className="grid items-start gap-6 xl:grid-cols-[1fr_20rem]">
        <Card className="xl:sticky xl:top-4">
          <CardHeader className="flex flex-row flex-wrap items-center justify-between gap-2">
            <CardTitle>Screen</CardTitle>
            {edit && (
              <div className="flex flex-wrap justify-end gap-2">
                <Button variant="outline" size="sm" onClick={() => place(posterBoard())}>
                  Poster
                </Button>
                <Button variant="outline" size="sm" onClick={() => place(boardLayout())}>
                  Board
                </Button>
                <Button variant="outline" size="sm" onClick={() => addPiece("text")}>
                  <Plus /> Title
                </Button>
                <Button variant="outline" size="sm" onClick={() => addPiece("badge")}>
                  Offer
                </Button>
                <Button variant="outline" size="sm" onClick={() => addPiece("bar")}>
                  Bar
                </Button>
                <Button variant="outline" size="sm" onClick={() => addPiece("products")}>
                  Products
                </Button>
                {style.elements.length > 0 && (
                  <Button variant="ghost" size="sm" onClick={() => place([])}>
                    List
                  </Button>
                )}
              </div>
            )}
          </CardHeader>
          <CardContent>
            {style.elements.length ? (
              <MenuCanvas
                elements={style.elements}
                background={style.background}
                accent={style.accent}
                ink={style.ink}
                disabled={!edit}
                selectedId={selectedId}
                onSelect={setSelectedId}
                onChange={(elements) => changeStyle({ ...style, elements })}
              />
            ) : (
              <div className="aspect-video overflow-auto rounded-xl border bg-muted/40 p-4">
                <ProductPreview style={style} />
              </div>
            )}
          </CardContent>
        </Card>
        <div className="grid content-start gap-6">
          <Card>
            <CardHeader>
              <CardTitle>Menu</CardTitle>
            </CardHeader>
            <CardContent>
              <div className="grid gap-2">
                <Label htmlFor="menu-name">Name</Label>
                <Input
                  id="menu-name"
                  value={name}
                  disabled={!edit}
                  maxLength={200}
                  onChange={(e) => {
                    setName(e.target.value);
                    setDirty(true);
                  }}
                />
              </div>
            </CardContent>
          </Card>
          {selected ? (
            <Card>
              <CardHeader className="flex flex-row items-center justify-between">
                <CardTitle className="capitalize">{selected.kind}</CardTitle>
              </CardHeader>
              <CardContent>
                <PieceInspector
                  element={selected}
                  accent={style.accent || SWATCH[style.preset].accent}
                  disabled={!edit}
                  onChange={(patch) =>
                    changeStyle({
                      ...style,
                      elements: style.elements.map((el) =>
                        el.id === selected.id ? { ...el, ...patch } : el,
                      ),
                    })
                  }
                  onRemove={() => place(style.elements.filter((el) => el.id !== selected.id))}
                />
              </CardContent>
            </Card>
          ) : (
            <p className="text-sm text-muted-foreground">
              {style.elements.length
                ? "Select a piece to change its words, colour, and entrance."
                : "Add a poster or a piece when the list is not the layout you want."}
            </p>
          )}
          <Card>
            <CardHeader>
              <CardTitle>Sections</CardTitle>
            </CardHeader>
            <CardContent>
              <MenuSectionsEditor
                sections={sections}
                edit={!!edit}
                products={products.data ?? []}
                onChange={(next) => {
                  editSections(next);
                }}
              />
            </CardContent>
          </Card>
          <LookForm style={style} disabled={!edit} onChange={changeStyle} />
        </div>
      </div>
      <ConfirmDialog
        open={deleting}
        onOpenChange={(open) => {
          setDeleting(open);
          if (!open) remove.reset();
        }}
        error={remove.error}
        title={`Delete ${board.name}?`}
        description="A menu that a screen shows can't be deleted: give that screen another one first."
        confirmLabel="Delete"
        destructive
        pending={remove.isPending}
        onConfirm={() => {
          setDirty(false);
          remove.mutate(undefined, { onSuccess: () => navigate("/menu") });
        }}
      />
      <ConfirmDialog
        open={blocker.state === "blocked"}
        onOpenChange={(open) => !open && blocker.reset?.()}
        title="Leave without saving?"
        description="Your changes to this menu will be lost."
        confirmLabel="Leave"
        destructive
        onConfirm={() => blocker.proceed?.()}
      />
    </>
  );
}

function LookForm({
  style,
  disabled,
  onChange,
}: {
  style: DraftStyle;
  disabled: boolean;
  onChange: (next: DraftStyle) => void;
}) {
  const set = (patch: Partial<DraftStyle>) => onChange({ ...style, ...patch });
  const [mode, setMode] = useState<"design" | "style">("design");
  const [source, setSource] = useState("");
  const [sourceError, setSourceError] = useState("");
  const density = style.density === "compact" ? 0 : style.density === "roomy" ? 2 : 1;
  const modes = (
    <ToggleGroup
      type="single"
      value={mode}
      disabled={disabled}
      onValueChange={(value) => {
        if (value !== "design" && value !== "style") return;
        if (value === "style") {
          setSource(JSON.stringify(styleSheet(style), null, 2));
          setSourceError("");
        }
        setMode(value);
      }}
    >
      <ToggleGroupItem value="design">Design</ToggleGroupItem>
      <ToggleGroupItem value="style">Style</ToggleGroupItem>
    </ToggleGroup>
  );
  return (
    <div className="grid gap-3">
      {modes}
      {mode === "style" ? (
        <Inspector title="Style">
          <p className="text-xs text-muted-foreground">
            This is the board’s stylesheet. 0 means follow the look. A change shows on the board as
            you type.
          </p>
          <Textarea
            aria-label="Menu style"
            value={source}
            disabled={disabled}
            spellCheck={false}
            onChange={(e) => {
              const text = e.target.value;
              setSource(text);
              const next = readStyle(text);
              if (typeof next === "string") setSourceError(next);
              else {
                setSourceError("");
                onChange(next);
              }
            }}
            className="min-h-[28rem] font-mono text-xs leading-5"
          />
          {sourceError ? <p className="text-xs text-destructive">{sourceError}</p> : null}
        </Inspector>
      ) : (
        <>
          <Inspector title="Looks">
            <ToggleGroup
              type="single"
              value={style.preset}
              disabled={disabled}
              onValueChange={(value) => {
                const preset = asPreset(value);
                if (!value) return;
                set({ preset, ...PRESET_PRODUCT[preset] });
              }}
            >
              {PRESETS.map((preset) => (
                <ToggleGroupItem key={preset.id} value={preset.id}>
                  {preset.label}
                </ToggleGroupItem>
              ))}
            </ToggleGroup>
            <p className="text-xs text-muted-foreground">
              {PRESETS.find((preset) => preset.id === style.preset)?.note} A preset fills the
              controls. Change any of them after.
            </p>
          </Inspector>
          <OptionRow
            title="Photo"
            value={style.photo}
            disabled={disabled}
            options={[
              ["left", "Beside", "Next to the name"],
              ["top", "Above", "Over the name"],
              ["wide", "Wide", "A short picture"],
              ["circle", "Round", "A circle"],
              ["none", "None", "No picture"],
            ]}
            onChange={(photo) => set({ photo })}
          />
          <OptionRow
            title="Price"
            value={style.price}
            disabled={disabled}
            options={[
              ["trailing", "Right", "Beside the name"],
              ["chip", "Chip", "A small label"],
              ["banner", "Bar", "A full bar"],
              ["below", "Below", "Under the name"],
            ]}
            onChange={(price) => set({ price })}
          />
          <OptionRow
            title="Name"
            value={style.name_style}
            disabled={disabled}
            options={[
              ["plain", "Plain", "As written"],
              ["banner", "Banner", "On the accent"],
              ["upper", "Capitals", "Upper case"],
            ]}
            onChange={(name_style) => set({ name_style })}
          />
          <OptionRow
            title="Card"
            value={style.card}
            disabled={disabled}
            options={[
              ["plain", "None", "No frame"],
              ["filled", "Filled", "A colour behind"],
              ["outline", "Outline", "A border"],
            ]}
            onChange={(card) => set({ card })}
          />
          <OptionRow
            title="Columns"
            value={String(style.columns) as "1" | "2" | "3"}
            disabled={disabled}
            options={[
              ["1", "1", "A list"],
              ["2", "2", "Two across"],
              ["3", "3", "A grid"],
            ]}
            onChange={(columns) => set({ columns: Number(columns) })}
          />
          <OptionRow
            title="Section"
            value={style.section}
            disabled={disabled}
            options={[
              ["text", "Text", "A quiet heading"],
              ["bar", "Bar", "A colour bar"],
              ["pill", "Pill", "A small chip"],
              ["none", "Hidden", "No heading"],
            ]}
            onChange={(section) => set({ section })}
          />
          <Inspector title="Spacing">
            <div className="flex items-center justify-between text-xs text-muted-foreground">
              <span>Compact</span>
              <span>Roomy</span>
            </div>
            <input
              aria-label="Spacing"
              type="range"
              min={0}
              max={2}
              step={1}
              disabled={disabled}
              value={density}
              onChange={(e) =>
                set({
                  density: (["compact", "regular", "roomy"] as const)[Number(e.target.value)],
                })
              }
              className="h-1.5 w-full cursor-pointer appearance-none rounded-full bg-muted accent-foreground disabled:cursor-not-allowed disabled:opacity-50"
            />
            <ToggleGroup
              type="single"
              value={style.align}
              disabled={disabled}
              onValueChange={(value) => {
                if (value === "start" || value === "center") set({ align: value });
              }}
            >
              <ToggleGroupItem value="start">Left</ToggleGroupItem>
              <ToggleGroupItem value="center">Centre</ToggleGroupItem>
            </ToggleGroup>
            <ToggleGroup
              type="single"
              value={style.radius}
              disabled={disabled}
              onValueChange={(value) => {
                if (value === "sharp" || value === "soft" || value === "round")
                  set({ radius: value });
              }}
            >
              <ToggleGroupItem value="sharp">Sharp</ToggleGroupItem>
              <ToggleGroupItem value="soft">Soft</ToggleGroupItem>
              <ToggleGroupItem value="round">Round</ToggleGroupItem>
            </ToggleGroup>
          </Inspector>
          <Inspector title="Type">
            <p className="text-xs text-muted-foreground">
              0 follows the look. Sizes are the core of the board, like a page’s type.
            </p>
            <TypeField
              id="menu-name-size"
              label="Name"
              value={style.name_size}
              max={96}
              disabled={disabled}
              onChange={(name_size) => set({ name_size })}
            />
            <TypeField
              id="menu-price-size"
              label="Price"
              value={style.price_size}
              max={96}
              disabled={disabled}
              onChange={(price_size) => set({ price_size })}
            />
            <TypeField
              id="menu-body-size"
              label="Body"
              value={style.body_size}
              max={48}
              disabled={disabled}
              onChange={(body_size) => set({ body_size })}
            />
            <TypeField
              id="menu-pad"
              label="Padding"
              value={style.pad}
              max={120}
              disabled={disabled}
              onChange={(pad) => set({ pad })}
            />
            <TypeField
              id="menu-gap"
              label="Gap"
              value={style.gap}
              max={80}
              disabled={disabled}
              onChange={(gap) => set({ gap })}
            />
            <TypeField
              id="menu-tracking"
              label="Tracking"
              value={style.tracking}
              min={-4}
              max={16}
              disabled={disabled}
              onChange={(tracking) => set({ tracking })}
            />
            <ToggleGroup
              type="single"
              value={style.weight || "auto"}
              disabled={disabled}
              onValueChange={(value) => {
                if (value === "auto") set({ weight: "" });
                else if (value === "regular" || value === "medium" || value === "bold")
                  set({ weight: value });
              }}
            >
              <ToggleGroupItem value="auto">Auto</ToggleGroupItem>
              <ToggleGroupItem value="regular">Regular</ToggleGroupItem>
              <ToggleGroupItem value="medium">Medium</ToggleGroupItem>
              <ToggleGroupItem value="bold">Bold</ToggleGroupItem>
            </ToggleGroup>
          </Inspector>
          <Inspector title="Colour">
            <ColorRow
              id="menu-background"
              label="Background"
              value={style.background}
              fallback={SWATCH[style.preset].bg}
              disabled={disabled}
              onChange={(background) => set({ background })}
            />
            <ColorRow
              id="menu-accent"
              label="Accent"
              value={style.accent}
              fallback={SWATCH[style.preset].accent}
              disabled={disabled}
              onChange={(accent) => set({ accent })}
            />
            <ColorRow
              id="menu-ink"
              label="Text"
              value={style.ink}
              fallback={SWATCH[style.preset].ink}
              disabled={disabled}
              onChange={(ink) => set({ ink })}
            />
            <ColorRow
              id="menu-muted"
              label="Secondary"
              value={style.muted}
              fallback={SWATCH[style.preset].muted.slice(0, 7)}
              disabled={disabled}
              onChange={(muted) => set({ muted })}
            />
            <ColorRow
              id="menu-card"
              label="Card"
              value={style.card_color}
              fallback={SWATCH[style.preset].bg}
              disabled={disabled}
              onChange={(card_color) => set({ card_color })}
            />
          </Inspector>
          <Inspector title="Show">
            <SwitchRow
              id="menu-photos"
              title="Photos"
              note="The product picture"
              checked={style.show_photos}
              disabled={disabled}
              onChange={(show_photos) => set({ show_photos })}
            />
            <SwitchRow
              id="menu-description"
              title="Descriptions"
              note="The line under the name"
              checked={style.show_description}
              disabled={disabled}
              onChange={(show_description) => set({ show_description })}
            />
            <SwitchRow
              id="menu-nutrition"
              title="Calories and allergens"
              note="Shown under the description"
              checked={style.show_nutrition}
              disabled={disabled}
              onChange={(show_nutrition) => set({ show_nutrition })}
            />
          </Inspector>
          <p className="px-1 text-xs text-muted-foreground">
            The screen on the left updates as you change these. Publish to send it.
          </p>
        </>
      )}
    </div>
  );
}

const SWATCH: Record<Preset, { bg: string; accent: string; ink: string; muted: string }> = {
  list: { bg: "#121214", accent: "#ffb020", ink: "#ffffff", muted: "#ffffff99" },
  deals: { bg: "#141414", accent: "#f5c518", ink: "#ffffff", muted: "#c8c8c8" },
  columns: { bg: "#f4f7f5", accent: "#1b8f3a", ink: "#142016", muted: "#3d4a40" },
  cards: { bg: "#f6f1e7", accent: "#f5c518", ink: "#1a1a1a", muted: "#5c5346" },
};

function paint(style: DraftStyle) {
  const base = SWATCH[style.preset];
  const hex = (value: string, fallback: string) =>
    /^#[0-9A-Fa-f]{6}$/.test(value) ? value : fallback;
  const accent = hex(style.accent, base.accent);
  return {
    bg: hex(style.background, base.bg),
    accent,
    ink: hex(style.ink, base.ink),
    muted: hex(style.muted, base.muted),
    card: hex(style.card_color, hex(style.background, base.bg)),
    onAccent: luminance(accent) > 0.6 ? "#1a1a1a" : "#ffffff",
  };
}

function luminance(hex: string) {
  const n = Number.parseInt(hex.slice(1), 16);
  const r = (n >> 16) & 255;
  const g = (n >> 8) & 255;
  const b = n & 255;
  return (r * 0.299 + g * 0.587 + b * 0.114) / 255;
}

/** The same arrangement the screen will draw, for one sample product. */
function ProductPreview({ style }: { style: DraftStyle }) {
  const color = paint(style);
  const radius = style.radius === "sharp" ? 0 : style.radius === "round" ? 28 : 12;
  const pad = style.pad || (style.density === "compact" ? 8 : style.density === "roomy" ? 20 : 12);
  const name = style.name_style === "upper" ? "CHEESE BURGER" : "Cheese Burger";
  const align = style.align === "center" ? "center" : "start";
  const photo = style.show_photos && style.photo !== "none";
  function sample() {
    const picture = (
      <div
        className="shrink-0 bg-white/20"
        style={{
          width: style.photo === "left" || style.photo === "circle" ? 64 : "100%",
          height: style.photo === "wide" ? 52 : 64,
          borderRadius: style.photo === "circle" ? 999 : radius,
          background: color.muted,
        }}
      />
    );
    const title = (
      <div
        className="font-semibold"
        style={{
          color: style.name_style === "banner" ? color.onAccent : color.ink,
          background: style.name_style === "banner" ? color.accent : "transparent",
          padding: style.name_style === "banner" ? "4px 8px" : 0,
          textAlign: align,
          fontSize: style.name_size || undefined,
          fontWeight:
            style.weight === "regular"
              ? 400
              : style.weight === "medium"
                ? 500
                : style.weight === "bold"
                  ? 700
                  : 600,
          letterSpacing: style.tracking ? `${style.tracking}px` : undefined,
        }}
      >
        {name}
      </div>
    );
    const price = (
      <div
        className="text-sm font-bold"
        style={{
          color: style.price === "chip" || style.price === "banner" ? color.onAccent : color.ink,
          background:
            style.price === "chip" || style.price === "banner" ? color.accent : "transparent",
          display: style.price === "banner" ? "block" : "inline-block",
          padding: style.price === "chip" || style.price === "banner" ? "2px 8px" : 0,
          borderRadius: style.price === "chip" ? 4 : 0,
          textAlign: align,
          fontSize: style.price_size || undefined,
          fontWeight: style.weight === "regular" ? 400 : style.weight === "bold" ? 700 : 700,
        }}
      >
        £12.00
      </div>
    );
    const copy = (
      <div className="min-w-0 flex-1" style={{ textAlign: align }}>
        {title}
        {style.show_description ? (
          <div
            className="text-xs"
            style={{ color: color.muted, fontSize: style.body_size || undefined }}
          >
            Toasted bun, cheese, pickle
          </div>
        ) : null}
        {style.show_nutrition ? (
          <div className="text-xs" style={{ color: color.muted }}>
            540 kcal · gluten
          </div>
        ) : null}
      </div>
    );
    let body: ReactNode;
    if (style.photo === "left" && photo) {
      body = (
        <div className="flex items-start gap-3">
          {picture}
          <div className="grid min-w-0 flex-1 gap-2">
            {style.price === "chip" || style.price === "banner" ? price : null}
            {copy}
            {style.price === "below" ? price : null}
          </div>
          {style.price === "trailing" ? price : null}
        </div>
      );
    } else if (style.price === "trailing" && style.photo !== "top" && style.photo !== "wide") {
      body = (
        <div className="flex items-start gap-3">
          {copy}
          {price}
        </div>
      );
    } else {
      body = (
        <div
          className="grid gap-2"
          style={{ justifyItems: align === "center" ? "center" : "stretch" }}
        >
          {photo ? picture : null}
          {style.price === "chip" || style.price === "banner" ? price : null}
          {style.price === "trailing" ? (
            <div className="flex items-start gap-3">
              {copy}
              {price}
            </div>
          ) : (
            copy
          )}
          {style.price === "below" ? price : null}
        </div>
      );
    }
    return body;
  }
  const count = Math.max(style.columns, 1);
  return (
    <div
      className="mx-auto w-full max-w-3xl overflow-hidden rounded-xl shadow-sm"
      style={{ background: color.bg }}
    >
      <div style={{ padding: pad + 16 }}>
        <div className="mb-4 text-2xl font-semibold" style={{ color: color.ink, textAlign: align }}>
          Lunch
        </div>
        {style.section !== "none" ? (
          <div
            className="mb-3 text-xs font-bold tracking-wide"
            style={{
              color:
                style.section === "text"
                  ? color.muted
                  : style.section === "bar"
                    ? "#fff"
                    : color.onAccent,
              background: style.section === "text" ? "transparent" : color.accent,
              borderRadius: style.section === "pill" ? 999 : 0,
              display: style.section === "pill" ? "inline-block" : "block",
              padding: style.section === "text" ? 0 : "4px 10px",
              textAlign: align,
            }}
          >
            Burgers
          </div>
        ) : null}
        <div
          className="grid"
          style={{ gridTemplateColumns: `repeat(${count}, minmax(0, 1fr))`, gap: style.gap || 12 }}
        >
          {Array.from({ length: count }, (_, index) => (
            <div
              key={index}
              style={{
                padding: style.card === "plain" ? 0 : 12,
                background: style.card === "filled" ? color.card : "transparent",
                border: style.card === "outline" ? `2px solid ${color.accent}` : undefined,
                borderRadius: radius,
              }}
            >
              {sample()}
            </div>
          ))}
        </div>
      </div>
    </div>
  );
}

function Inspector({ title, children }: { title: string; children: ReactNode }) {
  return (
    <div className="grid gap-3 rounded-2xl border bg-card p-4 text-card-foreground shadow-xs">
      <p className="text-sm font-medium">{title}</p>
      {children}
    </div>
  );
}

function OptionRow<T extends string>({
  title,
  value,
  options,
  disabled,
  onChange,
}: {
  title: string;
  value: T;
  options: [T, string, string][];
  disabled: boolean;
  onChange: (value: T) => void;
}) {
  return (
    <Inspector title={title}>
      <div
        className="grid gap-2"
        style={{ gridTemplateColumns: `repeat(${Math.min(options.length, 3)}, minmax(0, 1fr))` }}
      >
        {options.map(([id, label, note]) => {
          const on = value === id;
          return (
            <button
              key={id}
              type="button"
              disabled={disabled}
              onClick={() => onChange(id)}
              className={`rounded-xl border px-3 py-2.5 text-left transition-colors disabled:opacity-50 ${on ? "border-foreground bg-secondary" : "border-border bg-background hover:bg-muted/60"}`}
            >
              <span className="flex items-center justify-between gap-2">
                <span className="text-sm font-medium">{label}</span>
                <span
                  className={`size-3.5 shrink-0 rounded-full border ${on ? "border-foreground bg-foreground" : "border-muted-foreground/40"}`}
                />
              </span>
              <span className="mt-1 block text-xs text-muted-foreground">{note}</span>
            </button>
          );
        })}
      </div>
    </Inspector>
  );
}

function TypeField({
  id,
  label,
  value,
  min = 0,
  max,
  disabled,
  onChange,
}: {
  id: string;
  label: string;
  value: number;
  min?: number;
  max: number;
  disabled: boolean;
  onChange: (value: number) => void;
}) {
  return (
    <div className="flex items-center justify-between gap-3">
      <Label htmlFor={id}>{label}</Label>
      <Input
        id={id}
        type="number"
        min={min}
        max={max}
        value={value}
        disabled={disabled}
        onChange={(e) => {
          const next = Number(e.target.value);
          if (Number.isInteger(next) && next >= min && next <= max) onChange(next);
        }}
        className="h-8 w-20 text-right font-mono"
      />
    </div>
  );
}

function ColorRow({
  id,
  label,
  value,
  fallback,
  disabled,
  onChange,
}: {
  id: string;
  label: string;
  value: string;
  fallback: string;
  disabled: boolean;
  onChange: (value: string) => void;
}) {
  const shown = /^#[0-9A-Fa-f]{6}$/.test(value) ? value : fallback;
  return (
    <div className="flex items-center justify-between gap-3">
      <Label htmlFor={id}>{label}</Label>
      <div className="flex items-center gap-2">
        <span className="font-mono text-xs text-muted-foreground">{shown}</span>
        <input
          id={id}
          aria-label={label}
          type="color"
          disabled={disabled}
          value={/^#[0-9A-Fa-f]{6}$/.test(shown) ? shown : "#888888"}
          onChange={(e) => onChange(e.target.value)}
          className="size-7 cursor-pointer rounded-full border bg-transparent p-0.5 disabled:cursor-not-allowed"
        />
      </div>
    </div>
  );
}

function SwitchRow({
  id,
  title,
  note,
  checked,
  disabled,
  onChange,
}: {
  id: string;
  title: string;
  note: string;
  checked: boolean;
  disabled: boolean;
  onChange: (checked: boolean) => void;
}) {
  return (
    <div className="flex items-center justify-between gap-3">
      <div>
        <Label htmlFor={id}>{title}</Label>
        <p className="text-xs text-muted-foreground">{note}</p>
      </div>
      <Switch id={id} checked={checked} disabled={disabled} onCheckedChange={onChange} />
    </div>
  );
}
