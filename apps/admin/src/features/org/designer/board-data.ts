import type { BoardElement, BoardProduct, CardLook, CardPart } from "./board-view";

export type Section = { name: string; items: BoardProduct[] };

export const PLACEHOLDER: BoardProduct = { id: "", name: "Product", price: "", image: "" };

/** The menu's sections in order, as the published snapshot has them. */
export function sectionsOf(products: BoardProduct[]): Section[] {
  const out: Section[] = [];
  for (const item of products) {
    if (item.section === undefined) continue;
    const last = out[out.length - 1];
    if (last && last.name === item.section) last.items.push(item);
    else out.push({ name: item.section, items: [item] });
  }
  return out;
}

/** A product the screen can find: only those in the menu's sections. */
export function findProduct(products: BoardProduct[], id: string) {
  if (!id) return undefined;
  return products.find((item) => item.id === id && item.section !== undefined);
}

/** `_PagedProducts._menuForPage`, on its first page. */
export function pageOf(element: BoardElement, products: BoardProduct[]): Section[] {
  const all = sectionsOf(products);
  const want = element.category.trim().toLowerCase();
  if (!want && element.page_size <= 0) return all;
  const matched = all
    .flatMap((section) => section.items)
    .filter((item) => !want || (item.category ?? "").trim().toLowerCase() === want);
  const shown = element.page_size > 0 ? matched.slice(0, element.page_size) : matched;
  return [{ name: element.category.trim(), items: shown }];
}

/** `_withPhoto`. */
export function withPhoto(look: CardLook, photo: BoardElement["photo"]): CardLook {
  if (photo === "none") return { ...look, photo: "none", photos: false };
  if (photo === "inside") return { ...look, photo: "top" };
  if (photo === "") return look;
  return { ...look, photo, photos: true };
}

/** `_withCard`. */
export function withCard(look: CardLook, element: BoardElement): CardLook {
  const next = withPhoto(look, element.photo);
  return {
    ...next,
    price: element.price || next.price,
    nameStyle: element.name_style || next.nameStyle,
    card: element.card || next.card,
  };
}

/** The words a text part shows for a product. */
export function partLine(part: CardPart, product: BoardProduct) {
  if (part.field === "name") return product.name;
  if (part.field === "price") return product.price;
  if (part.field === "description") return product.description || "";
  return part.text;
}
