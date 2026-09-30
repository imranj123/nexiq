import type { LucideIcon } from "lucide-react";
import { Laptop, Moon, Sun } from "lucide-react";
import { useEffect, useState } from "react";
import { useNavigate } from "react-router-dom";
import {
  CommandDialog,
  CommandEmpty,
  CommandGroup,
  CommandInput,
  CommandItem,
  CommandList,
  CommandSeparator,
  CommandShortcut,
} from "@/components/ui/command";
import { useTheme } from "@/lib/theme";

export interface CommandEntry {
  label: string;
  icon?: LucideIcon;
  /** A route to open, or an action to run. */
  to?: string;
  run?: () => void;
  keywords?: string[];
}

/** ⌘K: jump to any page, or start a common action. */
export function CommandMenu({
  pages,
  actions = [],
  open,
  onOpenChange,
}: {
  pages: CommandEntry[];
  actions?: CommandEntry[];
  open: boolean;
  onOpenChange: (open: boolean) => void;
}) {
  const navigate = useNavigate();
  const { setTheme } = useTheme();

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key.toLowerCase() === "k" && (e.metaKey || e.ctrlKey)) {
        e.preventDefault();
        onOpenChange(!open);
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [open, onOpenChange]);

  function choose(entry: CommandEntry) {
    onOpenChange(false);
    if (entry.to) navigate(entry.to);
    entry.run?.();
  }

  const item = (e: CommandEntry) => {
    const Icon = e.icon;
    return (
      <CommandItem
        key={e.label}
        value={[e.label, ...(e.keywords ?? [])].join(" ")}
        onSelect={() => choose(e)}
      >
        {Icon && <Icon />}
        {e.label}
      </CommandItem>
    );
  };

  return (
    <CommandDialog open={open} onOpenChange={onOpenChange}>
      <CommandInput placeholder="Search pages and actions…" />
      <CommandList>
        <CommandEmpty>No results.</CommandEmpty>
        {actions.length > 0 && <CommandGroup heading="Actions">{actions.map(item)}</CommandGroup>}
        <CommandGroup heading="Go to">{pages.map(item)}</CommandGroup>
        <CommandSeparator />
        <CommandGroup heading="Theme">
          {item({ label: "Dark theme", icon: Moon, run: () => setTheme("dark") })}
          {item({ label: "Light theme", icon: Sun, run: () => setTheme("light") })}
          {item({ label: "Follow the system theme", icon: Laptop, run: () => setTheme("system") })}
        </CommandGroup>
      </CommandList>
    </CommandDialog>
  );
}

/** The button in the header that opens the menu, showing its shortcut. */
export function CommandButton({ onClick }: { onClick: () => void }) {
  const [mac] = useState(() => /Mac|iPhone|iPad/.test(navigator.platform));
  return (
    <button
      type="button"
      onClick={onClick}
      className="inline-flex h-9 w-full max-w-64 items-center gap-2 rounded-full border bg-muted/40 px-3 text-sm text-muted-foreground transition-colors hover:bg-muted sm:w-64"
    >
      <span className="flex-1 text-left">Search…</span>
      <CommandShortcut className="ml-0 rounded border bg-background px-1.5 py-0.5 font-mono text-[10px] tracking-normal">
        {mac ? "⌘" : "Ctrl"} K
      </CommandShortcut>
    </button>
  );
}
