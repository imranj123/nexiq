/** The layer kinds the card editor can show and edit. */
const CARD_EDITOR_KINDS = new Set(["text", "products", "badge", "bar"]);

type Layer = Record<string, unknown> & { id?: unknown; kind?: unknown };

function layers(raw: unknown): Layer[] {
  return Array.isArray(raw)
    ? raw.filter((el): el is Layer => Boolean(el) && typeof el === "object")
    : [];
}

/**
 * The style to save from the card editor: what it edited, over what the menu
 * already had. The designer saves the same style with more in it (layer
 * chrome, rotation, locks, image and product layers), and the card editor
 * must not drop that.
 *
 * - Top-level keys the editor sent win; one it sent as undefined is cleared.
 * - A layer the editor knows takes its edits over its saved fields.
 * - A layer the editor can't show stays where it was.
 * - A layer the editor deleted goes; one it made is added at the end.
 */
export function keepDesignerStyle(
  saved: Record<string, unknown> | null | undefined,
  edited: Record<string, unknown>,
): Record<string, unknown> {
  const out: Record<string, unknown> = { ...(saved ?? {}) };
  for (const [key, value] of Object.entries(edited)) {
    if (key === "elements") continue;
    if (value === undefined) delete out[key];
    else out[key] = value;
  }

  const editedById = new Map(layers(edited.elements).map((el) => [el.id, el]));
  const merged: Layer[] = [];
  for (const old of layers(saved?.elements)) {
    if (typeof old.kind !== "string" || !CARD_EDITOR_KINDS.has(old.kind)) {
      merged.push(old);
      continue;
    }
    const next = editedById.get(old.id);
    if (next) {
      merged.push({ ...old, ...next });
      editedById.delete(old.id);
    }
  }
  merged.push(...editedById.values());

  if (merged.length > 0) out.elements = merged;
  else delete out.elements;
  return out;
}
