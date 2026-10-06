import { Tabs as TabsPrimitive } from "radix-ui";
import type * as React from "react";
import { useCallback } from "react";
import { useGlide } from "@/lib/use-glide";
import { cn } from "@/lib/utils";

function Tabs({ className, ...props }: React.ComponentProps<typeof TabsPrimitive.Root>) {
  return (
    <TabsPrimitive.Root
      data-slot="tabs"
      className={cn("flex flex-col gap-4", className)}
      {...props}
    />
  );
}

// The selected pill glides between tabs on a spring.
function TabsList({
  className,
  children,
  ref,
  ...props
}: React.ComponentProps<typeof TabsPrimitive.List>) {
  const { listRef, pillRef } = useGlide('[data-slot="tabs-trigger"][data-state="active"]');
  const setRef = useCallback(
    (el: HTMLDivElement | null) => {
      listRef(el);
      if (typeof ref === "function") ref(el);
      else if (ref) ref.current = el;
    },
    [listRef, ref],
  );
  return (
    <TabsPrimitive.List
      ref={setRef}
      data-slot="tabs-list"
      className={cn(
        "group/tabs relative inline-flex h-10 w-fit max-w-full items-center justify-start overflow-x-auto rounded-full bg-muted p-1 text-muted-foreground",
        className,
      )}
      {...props}
    >
      <span
        ref={pillRef as React.Ref<HTMLSpanElement>}
        aria-hidden
        className="pointer-events-none absolute top-0 left-0 rounded-full bg-background opacity-0 shadow-sm transition-[transform,width,height] duration-(--spring) ease-spring"
      />
      {children}
    </TabsPrimitive.List>
  );
}

function TabsTrigger({ className, ...props }: React.ComponentProps<typeof TabsPrimitive.Trigger>) {
  return (
    <TabsPrimitive.Trigger
      data-slot="tabs-trigger"
      className={cn(
        "relative inline-flex h-full items-center justify-center gap-1.5 rounded-full px-3.5 text-sm font-medium whitespace-nowrap press focus-visible:ring-[3px] focus-visible:ring-ring/50 focus-visible:outline-none disabled:pointer-events-none disabled:opacity-50 data-[state=active]:bg-background data-[state=active]:text-foreground data-[state=active]:shadow-sm group-data-glide/tabs:data-[state=active]:bg-transparent group-data-glide/tabs:data-[state=active]:shadow-none [&_svg]:size-4",
        className,
      )}
      {...props}
    />
  );
}

function TabsContent({ className, ...props }: React.ComponentProps<typeof TabsPrimitive.Content>) {
  return (
    <TabsPrimitive.Content
      data-slot="tabs-content"
      className={cn("flex-1 outline-none", className)}
      {...props}
    />
  );
}

export { Tabs, TabsContent, TabsList, TabsTrigger };
