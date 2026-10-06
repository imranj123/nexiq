import type { ReactNode } from "react";
import { cn } from "@/lib/utils";

// Grouped rows sharing one card: large outer corners, hairline dividers —
// the Expressive "connected list" of the mobile app, on the web.

export function ConnectedList({
  children,
  className,
  ...props
}: {
  children: ReactNode;
  className?: string;
  "aria-label"?: string;
}) {
  return (
    <ul className={cn("divide-y overflow-hidden rounded-2xl border bg-card", className)} {...props}>
      {children}
    </ul>
  );
}

export function ConnectedRow({
  title,
  description,
  leading,
  trailing,
  onClick,
  className,
}: {
  title: ReactNode;
  description?: ReactNode;
  leading?: ReactNode;
  trailing?: ReactNode;
  onClick?: () => void;
  className?: string;
}) {
  const body = (
    <>
      {leading && <div className="shrink-0">{leading}</div>}
      <div className="min-w-0 flex-1">
        <div className="truncate text-sm font-medium">{title}</div>
        {description && <div className="truncate text-sm text-muted-foreground">{description}</div>}
      </div>
      {trailing && <div className="flex shrink-0 items-center gap-2">{trailing}</div>}
    </>
  );
  return (
    <li className={className}>
      {onClick ? (
        <button
          type="button"
          onClick={onClick}
          className="flex w-full items-center gap-3 px-4 py-3 text-left transition-colors duration-(--quick) ease-quick hover:bg-muted/50 focus-visible:bg-muted/50 focus-visible:outline-none active:bg-muted active:duration-0"
        >
          {body}
        </button>
      ) : (
        <div className="flex items-center gap-3 px-4 py-3">{body}</div>
      )}
    </li>
  );
}
