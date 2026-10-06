import { useCallback, useRef } from "react";

/**
 * A selection pill that glides to the chosen item instead of jumping, so
 * the change reads as one thing moving (tabs, segmented toggles). Attach
 * `listRef` to the container and render an element with `pillRef` inside
 * it. `selected` matches the chosen item. The list gets `data-glide` once
 * the pill is in place, for styles that hand the highlight over to it.
 * Without JS (or before it measures) the items keep their own highlight.
 */
export function useGlide(selected: string) {
  const pill = useRef<HTMLElement | null>(null);
  const cleanup = useRef<(() => void) | null>(null);

  const listRef = useCallback(
    (list: HTMLElement | null) => {
      cleanup.current?.();
      cleanup.current = null;
      if (!list) return;

      let placed = false;
      let watched: Element | null = null;
      const ro = new ResizeObserver(() => place());
      ro.observe(list);
      const place = () => {
        const p = pill.current;
        const item = list.querySelector<HTMLElement>(selected);
        if (!p) return;
        if (!item) {
          p.style.opacity = "0";
          delete list.dataset.glide;
          return;
        }
        // The first placement doesn't animate; later ones glide.
        if (item !== watched) {
          if (watched) ro.unobserve(watched);
          ro.observe(item);
          watched = item;
        }
        if (!placed) p.style.transition = "none";
        p.style.opacity = "1";
        // Measured against the list, so items may sit in nested wrappers.
        const l = list.getBoundingClientRect();
        const r = item.getBoundingClientRect();
        const x = r.left - l.left - list.clientLeft + list.scrollLeft;
        const y = r.top - l.top - list.clientTop + list.scrollTop;
        p.style.width = `${r.width}px`;
        p.style.height = `${r.height}px`;
        p.style.transform = `translate3d(${x}px, ${y}px, 0)`;
        if (!placed) {
          void p.offsetWidth; // commit before turning transitions back on
          p.style.transition = "";
          placed = true;
        }
        list.dataset.glide = "";
      };

      place();
      const mo = new MutationObserver(place);
      mo.observe(list, {
        subtree: true,
        attributes: true,
        attributeFilter: ["data-state", "data-active", "aria-selected", "aria-pressed"],
      });
      cleanup.current = () => {
        mo.disconnect();
        ro.disconnect();
      };
    },
    [selected],
  );

  return { listRef, pillRef: pill };
}
