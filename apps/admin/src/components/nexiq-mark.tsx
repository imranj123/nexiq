import { useId } from "react";
import { cn } from "@/lib/utils";

import { COOKIE, FRONT, REAR, SEAM } from "./nexiq-mark-paths";

/**
 * The NEXIQ badge in the current text colour, with the planes cut out so the
 * background shows through them. Size it with `size-*` classes.
 */
export function NexiqMark({ className, title }: { className?: string; title?: string }) {
  const mask = `nexiq-mark-${useId()}`;
  return (
    <svg
      viewBox="0 0 100 100"
      className={cn("shrink-0", className)}
      role={title ? "img" : undefined}
      aria-hidden={title ? undefined : true}
      aria-label={title}
    >
      <mask id={mask}>
        <rect width="100" height="100" fill="white" />
        <path d={REAR} fill="black" />
        <path d={SEAM} fill="white" />
        <path d={FRONT} fill="black" />
      </mask>
      <path d={COOKIE} fill="currentColor" mask={`url(#${mask})`} />
    </svg>
  );
}
