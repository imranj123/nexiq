import type { ReactNode } from "react";
import { Link } from "react-router-dom";
import {
  ArrowLeft,
  CheckCheck,
  ChevronDown,
  ChevronRight,
  ImageIcon,
  LayoutList,
  LayoutTemplate,
  Minus,
  MousePointer2,
  Redo2,
  Slash,
  Square,
  Tag,
  Type,
  Undo2,
} from "lucide-react";
import { Button } from "@/components/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { Separator } from "@/components/ui/separator";
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip";

const MOD =
  typeof navigator !== "undefined" && /Mac|iPhone|iPad/.test(navigator.platform) ? "⌘" : "Ctrl+";

export function Shortcut({ keys }: { keys: string }) {
  return (
    <span className="ml-auto pl-4 text-xs text-muted-foreground tabular-nums">
      {keys.replace("Mod+", MOD)}
    </span>
  );
}

function Tool({
  label,
  keys,
  disabled,
  active,
  onClick,
  children,
}: {
  label: string;
  keys?: string;
  disabled?: boolean;
  active?: boolean;
  onClick: () => void;
  children: ReactNode;
}) {
  return (
    <Tooltip>
      <TooltipTrigger asChild>
        <Button
          variant={active ? "secondary" : "ghost"}
          size="icon"
          className="size-8"
          aria-label={label}
          aria-pressed={active}
          disabled={disabled}
          onClick={onClick}
        >
          {children}
        </Button>
      </TooltipTrigger>
      <TooltipContent>
        {label}
        {keys ? <span className="ml-2 opacity-70">{keys.replace("Mod+", MOD)}</span> : null}
      </TooltipContent>
    </Tooltip>
  );
}

export type CardTool = "shape" | "name" | "price" | "description" | "words" | "picture";
export type BoardTool = "text" | "badge" | "bar" | "products" | "shape" | "image" | "line";

/** The designer's top bar. */
export function Toolbar({
  name,
  cardName,
  zoom,
  disabled,
  dirty,
  saving,
  publishing,
  canPublish,
  publishReady,
  canUndo,
  canRedo,
  cardFull,
  onExitCard,
  onBoardTool,
  onCardTool,
  onPoster,
  onBoard,
  onList,
  onUndo,
  onRedo,
  onZoom,
  onFit,
  onSave,
  onPublish,
}: {
  name: string;
  cardName: string | null;
  zoom: number;
  disabled: boolean;
  dirty: boolean;
  saving: boolean;
  publishing: boolean;
  canPublish: boolean;
  publishReady: boolean;
  canUndo: boolean;
  canRedo: boolean;
  cardFull: boolean;
  onExitCard: () => void;
  onBoardTool: (tool: BoardTool) => void;
  onCardTool: (tool: CardTool) => void;
  onPoster: () => void;
  onBoard: () => void;
  onList: () => void;
  onUndo: () => void;
  onRedo: () => void;
  onZoom: (zoom: number | "in" | "out") => void;
  onFit: () => void;
  onSave: () => void;
  onPublish: () => void;
}) {
  const inCard = cardName !== null;
  return (
    <div className="flex h-12 shrink-0 items-center gap-1 border-b bg-background px-2">
      <Button variant="ghost" size="icon" className="size-8" asChild>
        <Link to=".." aria-label="Back to the menu">
          <ArrowLeft />
        </Link>
      </Button>
      <nav aria-label="Where you are" className="flex min-w-0 items-center gap-1 text-sm">
        {inCard ? (
          <>
            <button
              type="button"
              className="truncate text-muted-foreground hover:text-foreground"
              onClick={onExitCard}
            >
              {name}
            </button>
            <ChevronRight className="size-3.5 shrink-0 text-muted-foreground" aria-hidden="true" />
            <span className="truncate font-medium">{cardName}</span>
          </>
        ) : (
          <span className="truncate font-medium">{name}</span>
        )}
      </nav>
      <Separator orientation="vertical" className="mx-2 h-5" />
      <div role="toolbar" aria-label="Tools" className="flex items-center gap-0.5">
        <Tool label="Move" keys="V" active onClick={() => undefined}>
          <MousePointer2 />
        </Tool>
        {inCard ? (
          <>
            <Tool
              label="Shape"
              keys="R"
              disabled={disabled || cardFull}
              onClick={() => onCardTool("shape")}
            >
              <Square />
            </Tool>
            <Tool
              label="Words"
              keys="T"
              disabled={disabled || cardFull}
              onClick={() => onCardTool("words")}
            >
              <Type />
            </Tool>
            <Tool
              label="Picture"
              disabled={disabled || cardFull}
              onClick={() => onCardTool("picture")}
            >
              <ImageIcon />
            </Tool>
            <DropdownMenu>
              <DropdownMenuTrigger asChild>
                <Button
                  variant="ghost"
                  size="sm"
                  className="h-8 gap-1 px-2"
                  disabled={disabled || cardFull}
                >
                  Product field <ChevronDown className="size-3.5" />
                </Button>
              </DropdownMenuTrigger>
              <DropdownMenuContent align="start">
                <DropdownMenuItem onSelect={() => onCardTool("name")}>Name</DropdownMenuItem>
                <DropdownMenuItem onSelect={() => onCardTool("price")}>Price</DropdownMenuItem>
                <DropdownMenuItem onSelect={() => onCardTool("description")}>
                  Description
                </DropdownMenuItem>
              </DropdownMenuContent>
            </DropdownMenu>
          </>
        ) : (
          <>
            <Tool label="Title" keys="T" disabled={disabled} onClick={() => onBoardTool("text")}>
              <Type />
            </Tool>
            <Tool label="Offer" disabled={disabled} onClick={() => onBoardTool("badge")}>
              <Tag />
            </Tool>
            <Tool label="Bar" disabled={disabled} onClick={() => onBoardTool("bar")}>
              <Minus />
            </Tool>
            <Tool label="Products" disabled={disabled} onClick={() => onBoardTool("products")}>
              <LayoutList />
            </Tool>
            <Tool label="Shape" keys="R" disabled={disabled} onClick={() => onBoardTool("shape")}>
              <Square />
            </Tool>
            <Tool label="Picture" disabled={disabled} onClick={() => onBoardTool("image")}>
              <ImageIcon />
            </Tool>
            <Tool label="Line" disabled={disabled} onClick={() => onBoardTool("line")}>
              <Slash />
            </Tool>
            <DropdownMenu>
              <DropdownMenuTrigger asChild>
                <Button variant="ghost" size="sm" className="h-8 gap-1 px-2" disabled={disabled}>
                  <LayoutTemplate /> Templates <ChevronDown className="size-3.5" />
                </Button>
              </DropdownMenuTrigger>
              <DropdownMenuContent align="start">
                <DropdownMenuItem onSelect={onPoster}>Poster</DropdownMenuItem>
                <DropdownMenuItem onSelect={onBoard}>Board</DropdownMenuItem>
                <DropdownMenuSeparator />
                <DropdownMenuItem onSelect={onList}>List (no layers)</DropdownMenuItem>
              </DropdownMenuContent>
            </DropdownMenu>
          </>
        )}
      </div>
      <div className="ml-auto flex items-center gap-1">
        <Tool label="Undo" keys="Mod+Z" disabled={disabled || !canUndo} onClick={onUndo}>
          <Undo2 />
        </Tool>
        <Tool label="Redo" keys="Mod+Shift+Z" disabled={disabled || !canRedo} onClick={onRedo}>
          <Redo2 />
        </Tool>
        <DropdownMenu>
          <DropdownMenuTrigger asChild>
            <Button
              variant="ghost"
              size="sm"
              className="h-8 w-20 justify-between px-2 tabular-nums"
              aria-label="Zoom"
            >
              {Math.round(zoom * 100)}% <ChevronDown className="size-3.5" />
            </Button>
          </DropdownMenuTrigger>
          <DropdownMenuContent align="end" className="w-48">
            <DropdownMenuItem onSelect={() => onZoom("in")}>
              Zoom in <Shortcut keys="Mod+=" />
            </DropdownMenuItem>
            <DropdownMenuItem onSelect={() => onZoom("out")}>
              Zoom out <Shortcut keys="Mod+-" />
            </DropdownMenuItem>
            <DropdownMenuItem onSelect={onFit}>
              Zoom to fit <Shortcut keys="Shift+1" />
            </DropdownMenuItem>
            <DropdownMenuSeparator />
            <DropdownMenuItem onSelect={() => onZoom(0.5)}>50%</DropdownMenuItem>
            <DropdownMenuItem onSelect={() => onZoom(1)}>
              100% <Shortcut keys="Shift+0" />
            </DropdownMenuItem>
            <DropdownMenuItem onSelect={() => onZoom(2)}>200%</DropdownMenuItem>
          </DropdownMenuContent>
        </DropdownMenu>
        <Separator orientation="vertical" className="mx-1 h-5" />
        {inCard ? (
          <Button variant="outline" size="sm" onClick={onExitCard}>
            Done
          </Button>
        ) : null}
        <Button
          variant="outline"
          size="sm"
          disabled={disabled || saving || !dirty}
          onClick={onSave}
        >
          Save
        </Button>
        {canPublish ? (
          <Button size="sm" disabled={publishing || !publishReady} onClick={onPublish}>
            <CheckCheck /> Publish
          </Button>
        ) : null}
      </div>
    </div>
  );
}
