import { CircleAlert, CircleCheck, Info, XIcon } from "lucide-react";
import { Toast as ToastPrimitive } from "radix-ui";
import { useSyncExternalStore } from "react";
import { cn } from "@/lib/utils";

// Toasts on Radix Toast. (sonner would inject an un-nonced <style> element,
// which the page's CSP refuses.) Call toast.success/error/info anywhere.

type Tone = "success" | "error" | "info";
interface ToastItem {
  id: number;
  tone: Tone;
  title: string;
  description?: string;
}

let items: ToastItem[] = [];
let next = 1;
const listeners = new Set<() => void>();

function emit() {
  for (const l of listeners) l();
}

function push(tone: Tone, title: string, description?: string) {
  items = [...items.slice(-3), { id: next++, tone, title, description }];
  emit();
}

function dismiss(id: number) {
  items = items.filter((t) => t.id !== id);
  emit();
}

// eslint-disable-next-line react-refresh/only-export-components
export const toast = {
  success: (title: string, description?: string) => push("success", title, description),
  error: (title: string, description?: string) => push("error", title, description),
  info: (title: string, description?: string) => push("info", title, description),
};

function subscribe(l: () => void) {
  listeners.add(l);
  return () => listeners.delete(l);
}

const icons = { success: CircleCheck, error: CircleAlert, info: Info };

export function Toaster() {
  const list = useSyncExternalStore(subscribe, () => items);
  return (
    <ToastPrimitive.Provider swipeDirection="right" duration={5000}>
      {list.map((t) => {
        const Icon = icons[t.tone];
        return (
          <ToastPrimitive.Root
            key={t.id}
            type={t.tone === "error" ? "foreground" : "background"}
            onOpenChange={(open) => !open && dismiss(t.id)}
            className={cn(
              "group pointer-events-auto relative flex w-full items-start gap-3 rounded-xl border material-popover motion-overlay p-4 pr-9 text-popover-foreground",
              // In from its edge; swiped away, it carries on the way it was thrown.
              "data-[state=open]:animate-in data-[state=open]:slide-in-from-bottom-4 data-[state=open]:fade-in-0 data-[state=closed]:animate-out data-[state=closed]:fade-out-0 data-[swipe=end]:slide-out-to-right-full",
              "data-[swipe=cancel]:translate-x-0 data-[swipe=cancel]:transition-transform data-[swipe=cancel]:duration-(--spring-bouncy) data-[swipe=cancel]:ease-spring-bouncy data-[swipe=end]:translate-x-(--radix-toast-swipe-end-x) data-[swipe=move]:translate-x-(--radix-toast-swipe-move-x) data-[swipe=move]:transition-none",
            )}
          >
            <Icon
              aria-hidden="true"
              className={cn(
                "mt-0.5 size-4 shrink-0",
                t.tone === "success" && "text-success",
                t.tone === "error" && "text-destructive",
                t.tone === "info" && "text-info",
              )}
            />
            <div className="grid gap-1">
              <ToastPrimitive.Title className="text-sm font-medium">{t.title}</ToastPrimitive.Title>
              {t.description && (
                <ToastPrimitive.Description className="text-sm text-muted-foreground">
                  {t.description}
                </ToastPrimitive.Description>
              )}
            </div>
            <ToastPrimitive.Close
              aria-label="Dismiss"
              className="absolute top-3 right-3 rounded-md p-0.5 opacity-60 hover:opacity-100"
            >
              <XIcon className="size-4" />
            </ToastPrimitive.Close>
          </ToastPrimitive.Root>
        );
      })}
      <ToastPrimitive.Viewport className="fixed right-0 bottom-0 z-[100] flex max-h-screen w-full flex-col gap-2 p-4 outline-none sm:max-w-sm" />
    </ToastPrimitive.Provider>
  );
}
