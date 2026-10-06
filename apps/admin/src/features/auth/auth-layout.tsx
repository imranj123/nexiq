import type { ReactNode } from "react";
import { NexiqMark } from "@/components/nexiq-mark";

/**
 * The sign-in pages' frame: one calm sheet in the middle of the page, with
 * the app icon above it and a soft glow of the brand behind. One task, so
 * nothing competes with it; the sheet rises in once, on a spring.
 */
export function AuthLayout({
  title,
  description,
  children,
  footer,
}: {
  title: string;
  description?: ReactNode;
  children: ReactNode;
  footer?: ReactNode;
}) {
  return (
    <div className="relative isolate grid min-h-svh place-items-center overflow-hidden px-5 py-12">
      <Glow />
      <main className="w-full max-w-[26rem] animate-in fade-in-0 slide-in-from-bottom-3 [--tw-duration:var(--spring)] [--tw-ease:var(--ease-spring)]">
        <header className="mb-8 flex flex-col items-center text-center">
          <AppIcon />
          <h1 className="mt-6 text-title">{title}</h1>
          {description && <div className="mt-1.5 text-muted-foreground">{description}</div>}
        </header>
        {/* Bigger fields than in the console: this page is one form. */}
        <div className="grid gap-5 rounded-3xl border material-thick p-6 sm:p-8 [&_[data-slot=input]]:h-11 [&_[data-slot=input]]:rounded-xl [&_[data-slot=input]]:px-3.5 [&_[data-slot=input]]:text-base">
          {children}
        </div>
        {footer && (
          <div className="mt-6 text-center text-sm text-balance text-muted-foreground">
            {footer}
          </div>
        )}
      </main>
    </div>
  );
}

/** NEXIQ's mark on its app tile: the same icon as on the phone. */
function AppIcon() {
  return (
    <div className="flex size-16 items-center justify-center rounded-[1.125rem] bg-gradient-to-b from-[oklch(0.72_0.16_45)] to-primary text-white shadow-[0_8px_24px_-6px] shadow-primary/45 ring-1 ring-black/5 ring-inset">
      <NexiqMark className="size-9" />
    </div>
  );
}

/** Two soft, blurred pools of the brand colour far behind the sheet. */
function Glow() {
  return (
    <div aria-hidden="true" className="pointer-events-none absolute inset-0 -z-10">
      <div className="absolute -top-40 left-1/2 size-[44rem] -translate-x-[70%] rounded-full bg-primary/14 blur-[120px] dark:bg-primary/7" />
      <div className="absolute -bottom-48 left-1/2 size-[36rem] -translate-x-[10%] rounded-full bg-[oklch(0.75_0.12_70)]/12 blur-[120px] dark:bg-[oklch(0.6_0.1_60)]/5" />
    </div>
  );
}

export function errorText(err: unknown, fallback: string): string {
  return err instanceof Error && err.message ? err.message : fallback;
}
