import type { ReactNode } from "react";
import { NexiqMark } from "@/components/nexiq-mark";
import { cn } from "@/lib/utils";

/**
 * The sign-in pages' frame: the mark, the title and one calm sheet in the
 * middle of the page, over slowly drifting, blurred fields of the brand's
 * warm colours. One task, so nothing competes with it. The pieces rise in
 * one after another; with reduced motion they and the backdrop stay still.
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
      <Backdrop />
      <main className="w-full max-w-[26rem]">
        <header className="mb-8 flex flex-col items-center text-center">
          <NexiqMark
            className={cn(
              "size-14 text-foreground drop-shadow-[0_6px_18px_oklch(0.6_0.17_40/0.35)]",
              rise(0),
            )}
          />
          <h1 className={cn("mt-6 text-display", rise(1))}>{title}</h1>
          {description && (
            <div className={cn("mt-2 text-lg text-muted-foreground", rise(1))}>{description}</div>
          )}
        </header>
        {/* Bigger fields than in the console: this page is one form. */}
        <div
          className={cn(
            "grid gap-5 rounded-[1.75rem] border border-white/40 material-thick p-6 sm:p-8 dark:border-white/8",
            "[&_[data-slot=input]]:h-11 [&_[data-slot=input]]:rounded-xl [&_[data-slot=input]]:px-3.5 [&_[data-slot=input]]:text-base",
            rise(2),
          )}
        >
          {children}
        </div>
        {footer && (
          <div
            className={cn("mt-6 text-center text-sm text-balance text-muted-foreground", rise(3))}
          >
            {footer}
          </div>
        )}
      </main>
    </div>
  );
}

const delays = [
  "[--tw-animation-delay:0ms]",
  "[--tw-animation-delay:70ms]",
  "[--tw-animation-delay:140ms]",
  "[--tw-animation-delay:210ms]",
];

/** Rises in on the default spring, the nth piece a moment after the last. */
function rise(n: number) {
  return cn(
    "animate-in fade-in-0 slide-in-from-bottom-3 [--tw-animation-fill-mode:both] [--tw-duration:var(--spring)] [--tw-ease:var(--ease-spring)]",
    delays[n],
  );
}

/**
 * Four soft fields of warm colour drifting on long, unrelated cycles, blurred
 * so they read as light rather than shapes, with a fine grain on top. Still
 * under reduced motion.
 */
function Backdrop() {
  const field =
    "absolute rounded-full blur-[90px] will-change-transform motion-reduce:animate-none";
  return (
    <div aria-hidden="true" className="pointer-events-none absolute inset-0 -z-10 overflow-hidden">
      <div
        className={cn(
          field,
          "-top-[20%] -left-[10%] size-[42rem] animate-drift-1 bg-primary/30 dark:bg-primary/22",
        )}
      />
      <div
        className={cn(
          field,
          "top-[30%] -right-[15%] size-[38rem] animate-drift-2 bg-[oklch(0.82_0.13_75)]/35 dark:bg-[oklch(0.62_0.13_65)]/18",
        )}
      />
      <div
        className={cn(
          field,
          "-bottom-[25%] left-[15%] size-[44rem] animate-drift-3 bg-[oklch(0.72_0.14_20)]/22 dark:bg-[oklch(0.5_0.15_20)]/18",
        )}
      />
      <div
        className={cn(
          field,
          "top-[5%] left-[45%] size-[26rem] animate-drift-4 bg-[oklch(0.78_0.08_320)]/18 dark:bg-[oklch(0.45_0.1_310)]/14",
        )}
      />
      <div className="absolute inset-0 grain opacity-[0.05] mix-blend-overlay dark:opacity-[0.07]" />
    </div>
  );
}

export function errorText(err: unknown, fallback: string): string {
  return err instanceof Error && err.message ? err.message : fallback;
}
