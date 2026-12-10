import "@fontsource/inter/400.css";
import "@fontsource/inter/500.css";
import { useLayoutEffect, useRef, type CSSProperties, type ReactNode } from "react";
import {
  badgeMetrics,
  barMetrics,
  cardRow,
  hexColor,
  lookWeight,
  onAccent,
  partRadius,
  partText,
  pieceSize,
  rowMetrics,
  titleFont,
} from "./board-metrics";
import {
  chromeBoxStyle,
  fillStyle,
  radiusPx,
  shadowStyle,
  strokeStyle,
  type LayerAlign,
  type LayerChrome,
  type LayerFit,
  type LayerShape,
} from "./chrome";
import { findProduct, pageOf, partLine, withCard, withPhoto, type Section } from "./board-data";

/**
 * How products are drawn on the board: the player's `MenuLook`. Sizes are the
 * TV's pixels at a scale of 1.
 */
export type CardLook = {
  photo: "left" | "top" | "circle" | "wide" | "none" | "cutout";
  price: "trailing" | "chip" | "banner" | "below";
  nameStyle: "plain" | "banner" | "upper";
  card: "plain" | "filled" | "outline";
  radius: number;
  accent: string;
  ink: string;
  muted: string;
  cardColor: string;
  align: "start" | "center";
  photos: boolean;
  description: boolean;
  gap: number;
  nameSize: number;
  priceSize: number;
  bodySize: number;
  weight: number;
  tracking: number;
};

/** One piece of a product card, placed as a percentage of the card. */
export type CardPart = LayerChrome & {
  id: string;
  kind: "shape" | "text" | "image";
  x: number;
  y: number;
  w: number;
  h: number;
  shape: LayerShape;
  field: "" | "name" | "price" | "description" | "text";
  text: string;
  size: number;
  color: string;
  align: LayerAlign;
  fit: LayerFit;
  source: "" | "product" | "media";
  media_id: string;
  points: { x: number; y: number }[];
  fade: "" | "top" | "right" | "bottom" | "left";
  angle: number;
  end: string;
};

export type LibraryPicture = { id: string; name: string; image: string };

/** One piece of a free board, placed as a percentage of the screen. */
export type BoardElement = LayerChrome & {
  id: string;
  kind: "text" | "products" | "product" | "badge" | "bar" | "shape" | "image" | "line";
  x: number;
  y: number;
  w: number;
  h: number;
  text: string;
  size: number;
  color: string;
  enter: "none" | "fade" | "rise" | "pop";
  delay: number;
  duration: number;
  ease: "linear" | "ease" | "ease-out";
  photo: "" | "left" | "top" | "circle" | "wide" | "none" | "inside" | "cutout";
  price: "" | "trailing" | "chip" | "banner" | "below";
  name_style: "" | "plain" | "banner" | "upper";
  card: "" | "plain" | "filled" | "outline";
  product_id: string;
  parts: CardPart[];
  category: string;
  page_size: number;
  page_every: number;
  page_enter: "" | "none" | "fade" | "slide";
  align: LayerAlign;
  shape: LayerShape;
  fit: LayerFit;
  source: "" | "product" | "media";
  media_id: string;
};

/**
 * A product as the screen gets it. `section` is the menu section it sits in;
 * a product with none is not on the menu, and the screen can't find it.
 */
export type BoardProduct = {
  id: string;
  name: string;
  price: string;
  image: string;
  description?: string;
  category?: string;
  section?: string;
};

const TV_FONT = "Inter, ui-sans-serif, system-ui, sans-serif";

/** `FittedBox(scaleDown)` around one line: shrinks, never grows. */
function FitText({
  text,
  width,
  height,
  style,
}: {
  text: string;
  width: number;
  height: number;
  style: CSSProperties;
}) {
  const ref = useRef<HTMLSpanElement>(null);
  const key = `${text}|${String(style.fontSize)}|${String(style.fontWeight)}|${width}|${height}`;
  useLayoutEffect(() => {
    const node = ref.current;
    if (!node) return;
    const w = node.offsetWidth;
    const h = node.offsetHeight;
    const fit = w > 0 && h > 0 ? Math.min(1, width / w, height / h) : 1;
    node.style.transform = `scale(${fit})`;
  }, [key, width, height]);
  return (
    <div className="flex h-full w-full items-center overflow-hidden">
      <span
        ref={ref}
        className="block shrink-0 whitespace-pre"
        style={{ ...style, transformOrigin: "left center" }}
      >
        {text}
      </span>
    </div>
  );
}

/** One layer of the board, filling its box (`width` × `height` TV px). */
export function PieceView({
  element,
  products,
  library,
  look,
  scale,
  width,
  height,
}: {
  element: BoardElement;
  products: BoardProduct[];
  library: LibraryPicture[];
  look: CardLook;
  scale: number;
  width: number;
  height: number;
}) {
  const size = pieceSize(element.size, scale);
  const fallback = element.kind === "bar" || element.kind === "badge" ? look.accent : look.ink;
  const color = hexColor(element.color, fallback);
  const base: CSSProperties = { fontFamily: TV_FONT };
  if (element.kind === "products") {
    const sections = pageOf(element, products);
    if (element.parts.length) {
      return (
        <div
          style={{ ...base, ...(element.fill_to ? fillStyle(color, element) : {}) }}
          className="h-full w-full overflow-hidden"
        >
          <CardRowView
            sections={sections}
            parts={element.parts}
            library={library}
            look={look}
            scale={scale}
            size={element.size}
            width={width}
            height={height}
          />
        </div>
      );
    }
    return (
      <div
        style={{ ...base, ...(element.fill_to ? fillStyle(color, element) : {}) }}
        className="h-full w-full overflow-hidden"
      >
        <ProductRows
          sections={sections}
          look={withPhoto(look, element.photo)}
          color={color}
          size={element.size}
          scale={scale}
        />
      </div>
    );
  }
  if (element.kind === "product") {
    const item = findProduct(products, element.product_id);
    if (!item) {
      return (
        <div style={base} className="flex h-full w-full items-center overflow-hidden">
          <span style={{ color, fontSize: size * 0.5 }}>Product</span>
        </div>
      );
    }
    if (element.parts.length) {
      return (
        <div
          style={{ ...base, ...(element.fill_to ? fillStyle(color, element) : {}) }}
          className="h-full w-full"
        >
          <CardParts
            parts={element.parts}
            product={item}
            library={library}
            look={look}
            scale={scale}
            width={width}
            height={height}
          />
        </div>
      );
    }
    return (
      <div
        style={{ ...base, ...(element.fill_to ? fillStyle(color, element) : {}) }}
        className="h-full w-full overflow-hidden"
      >
        <ProductCard product={item} look={withCard(look, element)} scale={scale} />
      </div>
    );
  }
  if (element.kind === "badge") {
    const m = badgeMetrics(element.size, scale);
    return (
      <div style={base} className="flex h-full w-full items-center">
        <span
          className="whitespace-nowrap"
          style={{
            ...fillStyle(color, element),
            color: onAccent(color),
            borderRadius: 999,
            padding: `${m.padY}px ${m.padX}px`,
            fontSize: m.font,
            fontWeight: 800,
          }}
        >
          {element.text || "Offer"}
        </span>
      </div>
    );
  }
  if (element.kind === "bar") {
    const m = barMetrics(element.size, scale);
    return (
      <div
        className="flex h-full w-full items-center overflow-hidden whitespace-nowrap"
        style={{
          ...base,
          ...fillStyle(color, element),
          color: onAccent(color),
          padding: `0 ${m.padX}px`,
          fontSize: m.font,
          fontWeight: element.weight ? lookWeight(element.weight) : 800,
          letterSpacing: m.tracking,
        }}
      >
        {element.text}
      </div>
    );
  }
  if (element.kind === "shape" || element.kind === "image" || element.kind === "line") {
    return <BoardArtFace element={element} library={library} look={look} scale={scale} />;
  }
  const weight = element.weight ? lookWeight(element.weight) : 800;
  const centered = element.align === "center";
  return (
    <FitText
      text={element.text}
      width={width}
      height={height}
      style={{
        ...base,
        color,
        fontSize: titleFont(element.size, scale),
        fontWeight: weight,
        lineHeight: 1.05,
        transformOrigin: centered ? "center center" : "left center",
      }}
    />
  );
}

function BoardArtFace({
  element,
  library,
  look,
  scale,
}: {
  element: BoardElement;
  library: LibraryPicture[];
  look: CardLook;
  scale: number;
}) {
  const fill = hexColor(element.color, element.kind === "line" ? "transparent" : look.accent);
  const round = radiusPx(element, scale, element.shape);
  const stroke = strokeStyle(element, scale);
  if (element.kind === "line") {
    const thick = Math.max(1, (element.stroke_width || 2) * scale);
    const ink = hexColor(element.stroke || element.color, look.ink);
    return (
      <div className="flex h-full w-full items-center">
        <div className="w-full" style={{ height: thick, ...fillStyle(ink, element) }} />
      </div>
    );
  }
  const picture =
    element.kind === "image"
      ? (library.find((item) => item.id === element.media_id)?.image ?? "")
      : "";
  return (
    <div
      className="h-full w-full overflow-hidden"
      style={{
        ...(element.kind === "image" && picture && !element.color && !element.fill_to
          ? {}
          : fillStyle(fill, element)),
        borderRadius: round,
        ...stroke,
      }}
    >
      {picture ? (
        <img
          src={picture}
          alt=""
          className={
            element.fit === "contain" ? "size-full object-contain" : "size-full object-cover"
          }
        />
      ) : null}
    </div>
  );
}

/** `_ProductBlock` without parts: a heading a section, then a row a product. */
function ProductRows({
  sections,
  look,
  color,
  size,
  scale,
}: {
  sections: Section[];
  look: CardLook;
  color: string;
  size: number;
  scale: number;
}) {
  const m = rowMetrics(size, scale, look.photo === "cutout");
  return (
    <div className="h-full w-full overflow-hidden">
      {sections.map((section, index) => (
        <div key={`${section.name}-${index}`}>
          {section.name ? (
            <div
              style={{
                color: look.accent,
                fontSize: m.heading,
                fontWeight: 800,
                paddingTop: m.headingTop,
                paddingBottom: m.headingBottom,
              }}
            >
              {section.name}
            </div>
          ) : null}
          {section.items.map((item, i) =>
            look.photo === "cutout" ? (
              <ProductCard key={`${item.id}-${i}`} product={item} look={look} scale={scale} />
            ) : (
              <div
                key={`${item.id}-${i}`}
                className="flex items-center"
                style={{ paddingTop: m.padY, paddingBottom: m.padY }}
              >
                {look.photos && look.photo !== "none" && item.image ? (
                  <img
                    src={item.image}
                    alt=""
                    className="shrink-0 object-cover"
                    style={{
                      width: m.photo,
                      height: m.photo,
                      borderRadius: 999,
                      marginRight: m.gap,
                    }}
                  />
                ) : null}
                <span
                  className="min-w-0 flex-1 truncate"
                  style={{ color, fontSize: m.text, lineHeight: 1.2 }}
                >
                  {item.name}
                </span>
                <span
                  className="shrink-0"
                  style={{ color: look.accent, fontSize: m.text, fontWeight: 700 }}
                >
                  {item.price}
                </span>
              </div>
            ),
          )}
        </div>
      ))}
    </div>
  );
}

/** `_Copy`: the name (and its banner) and the description. */
function Copy({ product, look, scale }: { product: BoardProduct; look: CardLook; scale: number }) {
  const name = look.nameStyle === "upper" ? product.name.toUpperCase() : product.name;
  const align = look.align === "center" ? "center" : "left";
  const title = (
    <span
      style={{
        color: look.nameStyle === "banner" ? onAccent(look.accent) : look.ink,
        fontSize: look.nameSize * scale,
        fontWeight: look.weight,
        letterSpacing: look.tracking,
        textAlign: align,
      }}
    >
      {name}
    </span>
  );
  return (
    <div
      className="flex min-w-0 flex-col"
      style={{ alignItems: look.align === "center" ? "center" : "flex-start", textAlign: align }}
    >
      {look.nameStyle === "banner" ? (
        <div style={{ background: look.accent, padding: `${6 * scale}px ${10 * scale}px` }}>
          {title}
        </div>
      ) : (
        title
      )}
      {look.description && product.description ? (
        <span
          className="line-clamp-3"
          style={{ color: look.muted, fontSize: look.bodySize * scale, textAlign: align }}
        >
          {product.description}
        </span>
      ) : null}
    </div>
  );
}

/** `_PriceMark`. */
function PriceMark({
  product,
  look,
  scale,
}: {
  product: BoardProduct;
  look: CardLook;
  scale: number;
}) {
  const onChip = look.price === "chip" || look.price === "banner";
  const label = (
    <span
      style={{
        color: onChip ? onAccent(look.accent) : look.ink,
        fontSize:
          (look.priceSize > 0 ? look.priceSize : look.price === "trailing" ? 22 : 16) * scale,
        fontWeight: look.weight,
      }}
    >
      {product.price}
    </span>
  );
  if (look.price === "chip") {
    return (
      <div
        className="flex flex-col"
        style={{ alignItems: look.align === "center" ? "center" : "flex-start" }}
      >
        <span
          style={{
            background: look.accent,
            borderRadius: 6,
            padding: `${4 * scale}px ${10 * scale}px`,
          }}
        >
          {label}
        </span>
      </div>
    );
  }
  if (look.price === "banner") {
    return (
      <div
        className="w-full"
        style={{ background: look.accent, padding: `${6 * scale}px ${10 * scale}px` }}
      >
        {label}
      </div>
    );
  }
  return <div className="flex shrink-0 flex-col items-end">{label}</div>;
}

/** `_Product`, with `_Frame` and `_Cutout`. */
function ProductCard({
  product,
  look,
  scale,
}: {
  product: BoardProduct;
  look: CardLook;
  scale: number;
}) {
  if (look.photo === "cutout") return <Cutout product={product} look={look} scale={scale} />;
  const showPhoto = look.photos && look.photo !== "none" && Boolean(product.image);
  const photoH = (look.photo === "wide" ? 120 : look.photo === "left" ? 84 : 150) * scale;
  const beside = look.photo === "left" || look.photo === "circle";
  const photo = showPhoto ? (
    <img
      src={product.image}
      alt=""
      className="shrink-0 object-cover"
      style={{
        height: photoH,
        width: look.photo === "circle" ? photoH : beside ? 84 * scale : "100%",
        borderRadius: look.photo === "circle" ? photoH : look.radius,
      }}
    />
  ) : null;
  const copy = <Copy product={product} look={look} scale={scale} />;
  const price = <PriceMark product={product} look={look} scale={scale} />;
  const cross = look.align === "center" ? "center" : "flex-start";
  const onTop = look.price === "chip" || look.price === "banner";
  let body: ReactNode;
  if (look.photo === "left" && photo) {
    body = (
      <div className="flex items-start">
        {photo}
        <div style={{ width: look.gap * scale }} />
        <div className="flex min-w-0 flex-1 flex-col" style={{ alignItems: cross }}>
          {onTop ? price : null}
          {onTop ? <div style={{ height: 6 * scale }} /> : null}
          {copy}
          {look.price === "below" ? <div style={{ height: 6 * scale }} /> : null}
          {look.price === "below" ? price : null}
        </div>
        {look.price === "trailing" ? price : null}
      </div>
    );
  } else if (look.price === "trailing" && look.photo !== "top" && look.photo !== "wide") {
    body = (
      <div className="flex items-start">
        <div className="min-w-0 flex-1">{copy}</div>
        {price}
      </div>
    );
  } else {
    body = (
      <div className="flex flex-col" style={{ alignItems: cross }}>
        {photo && look.photo !== "left" ? photo : null}
        {photo ? <div style={{ height: 8 * scale }} /> : null}
        {onTop ? price : null}
        {onTop ? <div style={{ height: 6 * scale }} /> : null}
        {look.price === "trailing" ? (
          <div className="flex w-full items-start">
            <div className="min-w-0 flex-1">{copy}</div>
            {price}
          </div>
        ) : (
          copy
        )}
        {look.price === "below" ? <div style={{ height: 6 * scale }} /> : null}
        {look.price === "below" ? price : null}
      </div>
    );
  }
  return (
    <div style={{ padding: `${look.gap * 0.5 * scale}px 0` }}>
      {look.card === "plain" ? (
        body
      ) : (
        <div
          style={{
            padding: 12 * scale,
            background: look.card === "filled" ? look.cardColor : undefined,
            borderRadius: look.radius,
            border: look.card === "outline" ? `2px solid ${look.accent}` : undefined,
          }}
        >
          {body}
        </div>
      )}
    </div>
  );
}

/** `_Cutout`: the picture hangs out of the top of the card. */
function Cutout({
  product,
  look,
  scale,
}: {
  product: BoardProduct;
  look: CardLook;
  scale: number;
}) {
  const show = look.photos && Boolean(product.image);
  return (
    <div style={{ paddingTop: show ? 48 * scale : 0 }}>
      <div className="relative flex justify-center">
        <div
          className="flex w-full flex-col items-center"
          style={{
            padding: `${(show ? 56 : 12) * scale}px ${12 * scale}px ${12 * scale}px`,
            background: look.card === "outline" ? undefined : look.cardColor,
            borderRadius: look.radius,
            border: look.card === "outline" ? `2px solid ${look.accent}` : undefined,
          }}
        >
          <Copy product={product} look={look} scale={scale} />
          <div style={{ height: 6 * scale }} />
          <PriceMark product={product} look={look} scale={scale} />
        </div>
        {show ? (
          <img
            src={product.image}
            alt=""
            className="absolute object-contain"
            style={{ top: -40 * scale, width: 96 * scale, height: 96 * scale }}
          />
        ) : null}
      </div>
    </div>
  );
}

/** `_ProductBlock` with parts: every product drawn from the same card. */
function CardRowView({
  sections,
  parts,
  library,
  look,
  scale,
  size,
  width,
  height,
}: {
  sections: Section[];
  parts: CardPart[];
  library: LibraryPicture[];
  look: CardLook;
  scale: number;
  size: number;
  width: number;
  height: number;
}) {
  const heading = sections.length === 1 ? (sections[0]?.name ?? "") : "";
  const items = sections.flatMap((section) => section.items);
  const row = cardRow(width, height, items.length, size, scale, Boolean(heading));
  return (
    <div className="flex h-full w-full flex-col items-start overflow-hidden">
      {heading ? (
        <span style={{ color: look.accent, fontSize: row.headFont, fontWeight: 800 }}>
          {heading}
        </span>
      ) : null}
      <div className="flex items-start" style={{ gap: row.gap }}>
        {items.map((item, index) => (
          <div
            key={`${item.id}-${index}`}
            className="shrink-0"
            style={{ width: row.cardW, height: row.cardH }}
          >
            <CardParts
              parts={parts}
              product={item}
              library={library}
              look={look}
              scale={scale}
              width={row.cardW}
              height={row.cardH}
            />
          </div>
        ))}
      </div>
    </div>
  );
}

/** `_CardComponent`: the parts, as a percentage of the card. */
export function CardParts({
  parts,
  product,
  library,
  look,
  scale,
  width,
  height,
}: {
  parts: CardPart[];
  product: BoardProduct;
  library: LibraryPicture[];
  look: CardLook;
  scale: number;
  width: number;
  height: number;
}) {
  return (
    <div className="relative h-full w-full overflow-hidden" style={{ fontFamily: TV_FONT }}>
      {parts.map((part) => (
        <div
          key={part.id}
          className="absolute"
          style={{
            left: `${part.x}%`,
            top: `${part.y}%`,
            width: `${part.w}%`,
            height: `${part.h}%`,
            ...chromeBoxStyle(part),
            ...shadowStyle(part, scale),
          }}
        >
          <PartFace
            part={part}
            product={product}
            library={library}
            look={look}
            scale={scale}
            width={(part.w / 100) * width}
            height={(part.h / 100) * height}
          />
        </div>
      ))}
    </div>
  );
}

function partFill(part: CardPart, accent: string) {
  const color = part.color ? hexColor(part.color, accent) : "transparent";
  if (part.fill_to) return String(fillStyle(color, part).background ?? color);
  if (!part.fade && !part.end && !part.angle) return color;
  const dir =
    part.fade === "top"
      ? "to top"
      : part.fade === "right"
        ? "to right"
        : part.fade === "bottom"
          ? "to bottom"
          : part.fade === "left"
            ? "to left"
            : `${part.angle || 0}deg`;
  return `linear-gradient(${dir}, ${color}, ${part.end ? hexColor(part.end, "transparent") : "transparent"})`;
}

function partOutline(points: { x: number; y: number }[]) {
  if (points.length < 3) return undefined;
  return `polygon(${points.map((point) => `${point.x}% ${point.y}%`).join(", ")})`;
}

function partPicture(part: CardPart, product: BoardProduct, library: LibraryPicture[]) {
  if (part.source === "product") return product.image;
  return library.find((item) => item.id === part.media_id)?.image ?? "";
}

/** `_CardLayer`: one part, filling its box (`width` × `height` TV px). */
export function PartFace({
  part,
  product,
  library,
  look,
  scale,
  width,
  height,
}: {
  part: CardPart;
  product: BoardProduct;
  library: LibraryPicture[];
  look: CardLook;
  scale: number;
  width: number;
  height: number;
}) {
  if (part.kind === "text") {
    const line = partLine(part, product);
    const m = partText(line, part.size, width, height, scale);
    const centered = part.align === "center";
    return (
      <div
        className="flex h-full w-full overflow-hidden"
        style={{
          padding: `${m.padY}px ${m.padX}px`,
          alignItems: "center",
          justifyContent: centered ? "center" : "flex-start",
        }}
      >
        <span
          className="line-clamp-2 min-w-0"
          style={{
            color: hexColor(part.color, look.ink),
            fontSize: m.font,
            fontWeight: part.weight ? lookWeight(part.weight) : 700,
            lineHeight: 1.05,
            textAlign: centered ? "center" : "left",
          }}
        >
          {line}
        </span>
      </div>
    );
  }
  const picture = partPicture(part, product, library);
  const points = part.points ?? [];
  const clip = partOutline(points);
  return (
    <div
      className="h-full w-full overflow-hidden"
      style={{
        background: partFill(part, look.accent),
        clipPath: clip,
        borderRadius: clip ? 0 : radiusPx(part, scale, part.shape) || partRadius(part.shape, scale),
        ...strokeStyle(part, scale),
      }}
    >
      {picture ? (
        <img
          src={picture}
          alt=""
          className={part.fit === "contain" ? "size-full object-contain" : "size-full object-cover"}
        />
      ) : null}
    </div>
  );
}
