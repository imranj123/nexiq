import type { BoardElement, BoardProduct, CardPart, LibraryPicture } from "./board-view";

/** The drag type a product carries from the Assets tab onto the board. */
export const PRODUCT_DRAG = "application/x-nexiq-product";

export function layerName(el: BoardElement, products: BoardProduct[]) {
  if (el.name) return el.name;
  if (el.kind === "product") return products.find((p) => p.id === el.product_id)?.name ?? "Product";
  if (el.kind === "products") return el.category || "Products";
  if (el.kind === "badge") return el.text || "Offer";
  if (el.kind === "bar") return el.text || "Bar";
  if (el.kind === "shape") return el.name || "Shape";
  if (el.kind === "image") return el.name || "Picture";
  if (el.kind === "line") return el.name || "Line";
  return el.name || el.text || "Title";
}

export function partName(part: CardPart, library: LibraryPicture[]) {
  if (part.name) return part.name;
  if (part.kind === "text") {
    if (part.field === "name") return "Name";
    if (part.field === "price") return "Price";
    if (part.field === "description") return "Description";
    return part.text || "Words";
  }
  if (part.kind === "image") {
    return library.find((item) => item.id === part.media_id)?.name || "Picture";
  }
  if (part.shape === "circle") return "Ellipse";
  if (part.shape === "rect") return "Rectangle";
  return "Rounded";
}
