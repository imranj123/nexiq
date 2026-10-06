import { ToggleGroup as ToggleGroupPrimitive } from "radix-ui";
import type * as React from "react";
import { useCallback } from "react";
import { useGlide } from "@/lib/use-glide";
import { cn } from "@/lib/utils";

// A connected segmented control: the items share one pill outline. With one
// choice (type="single") the selection pill glides to it on a spring.
function ToggleGroup({
  className,
  children,
  ref,
  ...props
}: React.ComponentProps<typeof ToggleGroupPrimitive.Root>) {
  const single = props.type === "single";
  const { listRef, pillRef } = useGlide(
    single ? '[data-slot="toggle-group-item"][data-state="on"]' : ":not(*)",
  );
  const setRef = useCallback(
    (el: HTMLDivElement | null) => {
      if (single) listRef(el);
      if (typeof ref === "function") ref(el);
      else if (ref) ref.current = el;
    },
    [single, listRef, ref],
  );
  return (
    <ToggleGroupPrimitive.Root
      ref={setRef}
      data-slot="toggle-group"
      className={cn(
        "group/toggle relative inline-flex w-fit items-center rounded-full border p-0.5",
        className,
      )}
      {...props}
    >
      {single && (
        <span
          ref={pillRef as React.Ref<HTMLSpanElement>}
          aria-hidden
          className="pointer-events-none absolute top-0 left-0 rounded-full bg-secondary opacity-0 transition-[transform,width,height] duration-(--spring) ease-spring"
        />
      )}
      {children}
    </ToggleGroupPrimitive.Root>
  );
}

function ToggleGroupItem({
  className,
  ...props
}: React.ComponentProps<typeof ToggleGroupPrimitive.Item>) {
  return (
    <ToggleGroupPrimitive.Item
      data-slot="toggle-group-item"
      className={cn(
        "relative inline-flex h-8 min-w-8 items-center justify-center gap-1.5 rounded-full px-3 text-sm font-medium text-muted-foreground press outline-none hover:text-foreground focus-visible:ring-[3px] focus-visible:ring-ring/50 disabled:pointer-events-none disabled:opacity-50 data-[state=on]:bg-secondary data-[state=on]:text-foreground group-data-glide/toggle:data-[state=on]:bg-transparent [&_svg]:size-4",
        className,
      )}
      {...props}
    />
  );
}

export { ToggleGroup, ToggleGroupItem };
