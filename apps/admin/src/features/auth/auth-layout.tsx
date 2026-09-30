import type { ReactNode } from "react";
import { NexiqMark } from "@/components/nexiq-mark";

/**
 * The sign-in pages' frame. On wide screens: the brand panel, with a picture
 * of what NEXIQ does (a screen showing a menu, and its status), beside an
 * open form. On small ones, just the form under the badge.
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
    <div className="grid min-h-svh lg:grid-cols-[1fr_1fr]">
      <aside className="relative hidden overflow-hidden bg-primary lg:flex lg:flex-col lg:justify-between lg:gap-10 lg:p-10">
        <div
          aria-hidden="true"
          className="absolute inset-0 bg-[radial-gradient(ellipse_at_top_left,oklch(1_0_0/0.22),transparent_55%),radial-gradient(ellipse_at_bottom_right,oklch(0.2_0.05_40/0.45),transparent_60%)]"
        />
        <div className="relative flex items-center gap-2 text-primary-foreground">
          <NexiqMark className="size-9" />
          <span className="text-lg font-semibold tracking-tight">NEXIQ</span>
        </div>
        <ScreenPreview />
        <div className="relative space-y-3 text-primary-foreground">
          <p className="max-w-md text-3xl leading-tight font-semibold tracking-tight">
            Every screen, every venue, one console.
          </p>
          <p className="max-w-md text-primary-foreground/80">
            Menus, playlists and schedules that reach your screens in seconds, and keep playing when
            the network doesn't.
          </p>
        </div>
      </aside>
      <main className="flex items-center justify-center px-6 py-10 sm:px-10">
        <div className="w-full max-w-md space-y-8">
          <div className="flex items-center gap-2 lg:hidden">
            <NexiqMark className="size-8 text-foreground" />
            <span className="font-semibold tracking-tight">NEXIQ</span>
          </div>
          <div className="space-y-2">
            <h1 className="text-3xl font-semibold tracking-tight">{title}</h1>
            {description && <div className="text-muted-foreground">{description}</div>}
          </div>
          <div className="grid gap-5">{children}</div>
          {footer && <div className="text-sm text-muted-foreground">{footer}</div>}
        </div>
      </main>
    </div>
  );
}

/**
 * A screen on its stand showing a menu board, with the two things the console
 * tells you about it. Decoration only.
 */
function ScreenPreview() {
  const item = (tone: string) => (
    // The picture takes whatever height the tile has left, so it never
    // outgrows the tile (a fixed aspect ratio did, in a short row).
    <div className="grid min-h-0 grid-rows-[1fr_auto_auto] gap-1.5 rounded-lg bg-white/5 p-2">
      <div className={`min-h-0 rounded-md ${tone}`} />
      <div className="h-1.5 w-3/4 rounded-full bg-white/50" />
      <div className="h-1.5 w-1/3 rounded-full bg-primary/80" />
    </div>
  );
  return (
    <div aria-hidden="true" className="relative mx-auto w-full max-w-lg px-6">
      <div className="rounded-2xl border border-white/25 bg-white/10 p-2.5 shadow-2xl shadow-black/25 backdrop-blur-sm">
        <div className="grid aspect-video grid-rows-[auto_1fr] gap-3 overflow-hidden rounded-xl bg-[oklch(0.18_0.01_50)] p-4">
          <div className="flex items-center justify-between">
            <div className="h-2.5 w-24 rounded-full bg-white/80" />
            <div className="h-2 w-10 rounded-full bg-primary" />
          </div>
          <div className="grid min-h-0 grid-cols-3 gap-3">
            {item("bg-gradient-to-br from-[oklch(0.75_0.15_60)] to-[oklch(0.55_0.18_35)]")}
            {item("bg-gradient-to-br from-[oklch(0.7_0.12_140)] to-[oklch(0.45_0.1_160)]")}
            {item("bg-gradient-to-br from-[oklch(0.72_0.14_20)] to-[oklch(0.5_0.16_10)]")}
          </div>
        </div>
      </div>
      <div className="mx-auto h-5 w-2 bg-white/20" />
      <div className="mx-auto h-1.5 w-24 rounded-full bg-white/25" />
      <Chip className="-top-4 left-0">
        <span className="size-2 rounded-full bg-[oklch(0.72_0.17_150)]" /> Lobby · Online
      </Chip>
      <Chip className="right-0 bottom-10">Menu published · just now</Chip>
    </div>
  );
}

function Chip({ className, children }: { className: string; children: ReactNode }) {
  return (
    <div
      className={`absolute flex items-center gap-2 rounded-full bg-white px-3 py-1.5 text-xs font-medium text-[oklch(0.2_0.006_56)] shadow-lg shadow-black/20 ${className}`}
    >
      {children}
    </div>
  );
}

export function errorText(err: unknown, fallback: string): string {
  return err instanceof Error && err.message ? err.message : fallback;
}
