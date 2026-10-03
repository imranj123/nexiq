import type { ReactNode } from "react";
import { EmptyState } from "@/components/empty-state";
import { Badge } from "@/components/ui/badge";
import { UtensilsCrossed } from "lucide-react";
import type { DraftSection } from "./menu-sections-editor";
import { money } from "./menu-utils";
import type { Product } from "./queries";

export type MenuPreviewStyle = {
  preset?: string;
  background?: string;
  accent?: string;
  ink?: string;
  muted?: string;
  card_color?: string;
  columns?: number;
  show_photos?: boolean;
  show_description?: boolean;
  gap?: number;
  radius?: string;
  card?: string;
  section?: string;
  align?: string;
};

const SWATCH: Record<string, { bg: string; accent: string; ink: string; muted: string }> = {
  list: { bg: "#121214", accent: "#ffb020", ink: "#ffffff", muted: "#ffffff99" },
  deals: { bg: "#141414", accent: "#f5c518", ink: "#ffffff", muted: "#c8c8c8" },
  columns: { bg: "#f4f7f5", accent: "#1b8f3a", ink: "#142016", muted: "#3d4a40" },
  cards: { bg: "#f6f1e7", accent: "#f5c518", ink: "#1a1a1a", muted: "#5c5346" },
};

function paint(style: MenuPreviewStyle) {
  const preset = style.preset && SWATCH[style.preset] ? style.preset : "list";
  const base = SWATCH[preset];
  const hex = (value: string | undefined, fallback: string) =>
    value && /^#[0-9A-Fa-f]{6}$/.test(value) ? value : fallback;
  const accent = hex(style.accent, base.accent);
  return {
    bg: hex(style.background, base.bg),
    accent,
    ink: hex(style.ink, base.ink),
    muted: hex(style.muted, base.muted),
    card: hex(style.card_color, hex(style.background, base.bg)),
    columns: Math.max(
      1,
      Math.min(3, style.columns || (preset === "cards" || preset === "deals" ? 3 : 1)),
    ),
    radius: style.radius === "sharp" ? 0 : style.radius === "round" ? 28 : 12,
  };
}

function productById(products: Product[], id: string) {
  return products.find((p) => p.id === id);
}

/** Renders the menu draft the way operators expect — real sections and products, not demo placeholders. */
export function MenuLivePreview({
  menuName,
  sections,
  products,
  style,
  compact,
}: {
  menuName: string;
  sections: DraftSection[];
  products: Product[];
  style: MenuPreviewStyle;
  compact?: boolean;
}) {
  const color = paint(style);
  const align = style.align === "center" ? "center" : "start";
  const hasItems = sections.some((s) => s.items.length > 0);

  if (!hasItems) {
    return (
      <EmptyState
        icon={UtensilsCrossed}
        title="Your menu is empty"
        description="Import your menu from CSV or start adding items manually."
      />
    );
  }

  return (
    <div
      className="mx-auto w-full overflow-hidden rounded-xl shadow-sm"
      style={{ background: color.bg, maxWidth: compact ? "48rem" : undefined }}
    >
      <div style={{ padding: compact ? 16 : 24 }}>
        <div
          className="mb-4 font-semibold"
          style={{ color: color.ink, textAlign: align, fontSize: compact ? "1.25rem" : "1.5rem" }}
        >
          {menuName || "Menu"}
        </div>
        {sections.map((section, si) => {
          if (!section.items.length) return null;
          return (
            <div key={`${section.name}-${si}`} className="mb-6">
              {style.section !== "none" && section.name ? (
                <div
                  className="mb-3 text-xs font-bold tracking-wide"
                  style={{
                    color: style.section === "text" ? color.muted : "#fff",
                    background: style.section === "text" ? "transparent" : color.accent,
                    borderRadius: style.section === "pill" ? 999 : 0,
                    display: style.section === "pill" ? "inline-block" : "block",
                    padding: style.section === "text" ? 0 : "4px 10px",
                    textAlign: align,
                  }}
                >
                  {section.name}
                </div>
              ) : (
                <div className="mb-2 text-sm font-medium" style={{ color: color.ink }}>
                  {section.name}
                </div>
              )}
              <div
                className="grid"
                style={{
                  gridTemplateColumns: `repeat(${color.columns}, minmax(0, 1fr))`,
                  gap: style.gap || 12,
                }}
              >
                {section.items.map((item, ii) => {
                  const p = productById(products, item.product_id);
                  if (!p) return null;
                  return (
                    <MenuItemTile
                      key={`${item.product_id}-${ii}`}
                      product={p}
                      color={color}
                      style={style}
                      align={align}
                    />
                  );
                })}
              </div>
            </div>
          );
        })}
      </div>
    </div>
  );
}

function MenuItemTile({
  product,
  color,
  style,
  align,
}: {
  product: Product;
  color: ReturnType<typeof paint>;
  style: MenuPreviewStyle;
  align: "start" | "center";
}) {
  const showPhoto = style.show_photos !== false;
  const body: ReactNode = (
    <>
      {showPhoto ? (
        <div
          className="mb-2 w-full bg-white/15"
          style={{ height: 64, borderRadius: color.radius }}
        />
      ) : null}
      <div className="font-semibold" style={{ color: color.ink, textAlign: align }}>
        {product.name}
      </div>
      {style.show_description !== false && product.description ? (
        <div className="text-xs" style={{ color: color.muted, textAlign: align }}>
          {product.description}
        </div>
      ) : null}
      <div
        className="mt-1 flex flex-wrap items-center gap-2"
        style={{ justifyContent: align === "center" ? "center" : "flex-start" }}
      >
        <span className="text-sm font-bold" style={{ color: color.accent }}>
          {money(product.price_cents, product.currency)}
        </span>
        {product.sold_out ? <Badge variant="secondary">Sold out</Badge> : null}
        {product.offer ? <Badge>{product.offer.label || "Offer"}</Badge> : null}
      </div>
    </>
  );
  return (
    <div
      style={{
        padding: style.card === "plain" ? 8 : 12,
        background: style.card === "filled" ? color.card : "transparent",
        border: style.card === "outline" ? `2px solid ${color.accent}` : undefined,
        borderRadius: color.radius,
      }}
    >
      {body}
    </div>
  );
}
