import type { LucideIcon } from "lucide-react";
import { Fragment, useEffect, useRef, useState, type ReactNode, type Ref } from "react";
import { Link, NavLink, Outlet, useLocation, useMatches } from "react-router-dom";
import { CommandButton, CommandMenu, type CommandEntry } from "@/components/command-menu";
import { UserMenu } from "@/components/user-menu";
import {
  Breadcrumb,
  BreadcrumbItem,
  BreadcrumbLink,
  BreadcrumbList,
  BreadcrumbPage,
  BreadcrumbSeparator,
} from "@/components/ui/breadcrumb";
import { Separator } from "@/components/ui/separator";
import {
  Sidebar,
  SidebarContent,
  SidebarFooter,
  SidebarGroup,
  SidebarGroupLabel,
  SidebarHeader,
  SidebarInset,
  SidebarMenu,
  SidebarMenuButton,
  SidebarMenuItem,
  SidebarProvider,
  SidebarTrigger,
  useSidebar,
} from "@/components/ui/sidebar";
import { NexiqMark } from "@/components/nexiq-mark";
import { useGlide } from "@/lib/use-glide";
import { TooltipProvider } from "@/components/ui/tooltip";

export interface NavItem {
  to: string;
  label: string;
  icon: LucideIcon;
  /** Match the path exactly (the index route). */
  end?: boolean;
}

export interface NavGroup {
  label?: string;
  items: NavItem[];
}

/** A route's breadcrumb label: `handle: { crumb: "Screens" }`. `full` fills the viewport and does not scroll the page. */
export interface RouteHandle {
  crumb?: string;
  full?: boolean;
}

function Crumbs() {
  const matches = useMatches();
  const crumbs: { path: string; label: string }[] = [];
  for (const m of matches) {
    const label = (m.handle as RouteHandle | undefined)?.crumb;
    if (!label) continue;
    // An index route shares its parent's path: the more specific label wins.
    if (crumbs.at(-1)?.path === m.pathname) crumbs.pop();
    crumbs.push({ path: m.pathname, label });
  }
  if (!crumbs.length) return null;
  return (
    <Breadcrumb className="hidden sm:block">
      <BreadcrumbList>
        {crumbs.map((c, i) => (
          <Fragment key={c.path}>
            {i > 0 && <BreadcrumbSeparator />}
            <BreadcrumbItem>
              {i === crumbs.length - 1 ? (
                <BreadcrumbPage>{c.label}</BreadcrumbPage>
              ) : (
                <BreadcrumbLink asChild>
                  <Link to={c.path}>{c.label}</Link>
                </BreadcrumbLink>
              )}
            </BreadcrumbItem>
          </Fragment>
        ))}
      </BreadcrumbList>
    </Breadcrumb>
  );
}

function NavLinks({ nav }: { nav: NavGroup[] }) {
  const { isMobile, setMobileOpen } = useSidebar();
  const location = useLocation();
  return (
    <>
      {nav.map((group, gi) => (
        <SidebarGroup key={group.label ?? gi}>
          {group.label && <SidebarGroupLabel>{group.label}</SidebarGroupLabel>}
          <SidebarMenu>
            {group.items.map((item) => {
              const active = item.end
                ? location.pathname === item.to
                : location.pathname === item.to || location.pathname.startsWith(item.to + "/");
              return (
                <SidebarMenuItem key={item.to}>
                  <SidebarMenuButton asChild isActive={active} tooltip={item.label}>
                    <NavLink
                      to={item.to}
                      end={item.end}
                      onClick={() => isMobile && setMobileOpen(false)}
                    >
                      <item.icon aria-hidden="true" />
                      <span>{item.label}</span>
                    </NavLink>
                  </SidebarMenuButton>
                </SidebarMenuItem>
              );
            })}
          </SidebarMenu>
        </SidebarGroup>
      ))}
    </>
  );
}

/** The main navigation, with the current page's pill gliding between items. */
function GlidingNav({ children }: { children: ReactNode }) {
  const { listRef, pillRef } = useGlide('[data-slot="sidebar-menu-button"][data-active="true"]');
  return (
    <nav ref={listRef} aria-label="Main" className="group/nav relative isolate">
      <span
        ref={pillRef as Ref<HTMLSpanElement>}
        aria-hidden
        className="pointer-events-none absolute top-0 left-0 -z-10 rounded-full bg-sidebar-primary/15 opacity-0 transition-[transform,width,height] duration-(--spring) ease-spring"
      />
      {children}
    </nav>
  );
}

/**
 * The consoles' frame: a collapsible, grouped sidebar; a header with the
 * breadcrumbs, ⌘K search and the account menu; and the page.
 */
export function AppShell({
  brand,
  nav,
  sidebarTop,
  sidebarBottom,
  headerEnd,
  banner,
  actions,
  securityPath,
}: {
  brand: ReactNode;
  nav: NavGroup[];
  /** Under the brand: the workspace switcher, Quick create. */
  sidebarTop?: ReactNode;
  sidebarBottom?: ReactNode;
  headerEnd?: ReactNode;
  /** Across the top of the page: the support-session notice. */
  banner?: ReactNode;
  actions?: CommandEntry[];
  securityPath?: string;
}) {
  const [searching, setSearching] = useState(false);
  const header = useRef<HTMLElement>(null);
  const main = useRef<HTMLDivElement>(null);
  const { pathname } = useLocation();

  // Content scrolling under the bar fades out beneath it; at the top there's
  // nothing under it, so no edge.
  useEffect(() => {
    const onScroll = () => {
      const el = header.current;
      if (!el) return;
      if (window.scrollY > 0) el.dataset.scrolled = "";
      else delete el.dataset.scrolled;
    };
    onScroll();
    window.addEventListener("scroll", onScroll, { passive: true });
    return () => window.removeEventListener("scroll", onScroll);
  }, []);

  // A new page cross-fades in; the frame around it stays put. No slide, so
  // it reads the same with reduced motion.
  useEffect(() => {
    main.current?.animate?.([{ opacity: 0.4 }, { opacity: 1 }], {
      duration: 220,
      easing: "cubic-bezier(0.2, 0, 0, 1)",
    });
  }, [pathname]);
  const full = useMatches().some((m) => (m.handle as RouteHandle | undefined)?.full);
  const pages = nav.flatMap((g) =>
    g.items.map((i) => ({ label: i.label, icon: i.icon, to: i.to })),
  );

  return (
    <TooltipProvider>
      <SidebarProvider>
        <a
          href="#main"
          className="sr-only z-50 rounded-full bg-primary px-4 py-2 text-primary-foreground focus:not-sr-only focus:fixed focus:top-2 focus:left-2"
        >
          Skip to content
        </a>
        <Sidebar>
          <SidebarHeader>
            <div className="flex h-10 items-center gap-2 px-1.5 group-data-[state=collapsed]:justify-center group-data-[state=collapsed]:px-0">
              {brand}
            </div>
            {sidebarTop}
          </SidebarHeader>
          <SidebarContent>
            <GlidingNav>
              <NavLinks nav={nav} />
            </GlidingNav>
          </SidebarContent>
          {sidebarBottom && <SidebarFooter>{sidebarBottom}</SidebarFooter>}
        </Sidebar>
        <SidebarInset className={full ? "h-svh min-w-0 overflow-hidden" : undefined}>
          {banner}
          <header
            ref={header}
            className="sticky top-0 z-20 flex h-14 shrink-0 items-center gap-2 px-3 material-chrome scroll-edge not-data-scrolled:after:opacity-0 after:transition-opacity after:duration-(--quick) sm:px-4"
          >
            <SidebarTrigger />
            <Separator orientation="vertical" className="mr-1 h-5!" />
            <Crumbs />
            <div className="ml-auto flex items-center gap-2">
              <div className="hidden sm:block">
                <CommandButton onClick={() => setSearching(true)} />
              </div>
              {headerEnd}
              <UserMenu securityPath={securityPath} />
            </div>
          </header>
          <div
            ref={main}
            id="main"
            tabIndex={-1}
            className={
              full
                ? "flex min-h-0 flex-1 flex-col overflow-hidden outline-none"
                : "mx-auto w-full max-w-[1680px] flex-1 space-y-6 px-4 py-6 outline-none sm:px-6 lg:px-8 2xl:px-10"
            }
          >
            <Outlet />
          </div>
        </SidebarInset>
        <CommandMenu pages={pages} actions={actions} open={searching} onOpenChange={setSearching} />
      </SidebarProvider>
    </TooltipProvider>
  );
}

/** The NEXIQ wordmark with a console's name beside it. */
export function Brand({ sub }: { sub?: string }) {
  return (
    <Link
      to="/"
      className="flex min-w-0 items-center gap-2 rounded-lg outline-none focus-visible:ring-2 focus-visible:ring-ring"
    >
      <NexiqMark className="size-8 text-foreground" />
      <span className="grid min-w-0 leading-tight group-data-[state=collapsed]:hidden">
        <span className="font-semibold tracking-tight">NEXIQ</span>
        {sub && <span className="truncate text-xs text-muted-foreground">{sub}</span>}
      </span>
    </Link>
  );
}
