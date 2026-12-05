// The window: a sidebar of connected cards and the library, a toolbar, the page, and a status bar.
// Built from Lime tokens; Lime has no desktop shell component (a coverage gap, composed here).

import type { ReactNode } from 'react'
import { Activity, Chip, Download, Icon, Screen, WifiOff } from '@/components/lime/icon'
import { Badge } from '@/components/lime/ui/badge'
import { Button, Spinner } from '@/components/lime/ui/button'
import { formatBytes } from '@/lib/format'
import type { Drive } from '@/lib/types'

export type View = { kind: 'card'; driveId: string } | { kind: 'home' } | { kind: 'library' } | { kind: 'activity' }

type RowProps = {
  icon: Parameters<typeof Icon>[0]['icon']
  label: string
  detail?: ReactNode
  current?: boolean
  disabled?: boolean
  onClick?: () => void
}

/** A sidebar row: Lime's ghost Button, or secondary for the current page. */
function Row({ icon, label, detail, current, disabled, onClick }: RowProps) {
  return (
    // The current row sits on Lime's selected-row wash; a secondary button matched the sidebar and vanished.
    <li className={current ? 'rounded-control bg-accent-wash' : undefined}>
      <Button
        variant="ghost"
        size="sm"
        onClick={onClick}
        disabled={disabled}
        aria-current={current ? 'page' : undefined}
        icon={<Icon icon={icon} size={16} />}
        className="w-full"
      >
        <span className="min-w-0 flex-1 truncate text-start">{label}</span>
        {detail}
      </Button>
    </li>
  )
}

type SidebarProps = {
  drives: Drive[]
  view: View
  busyDriveId: string | null
  softwareCount: number
  online: string
  onNavigate: (view: View) => void
}

export function Sidebar({ drives, view, busyDriveId, softwareCount, online, onNavigate }: SidebarProps) {
  return (
    <nav aria-label="Sidebar" className="flex w-60 shrink-0 flex-col gap-4 border-e border-line bg-surface-2 px-2 pb-3">
      <div data-tauri-drag-region className="h-12 shrink-0" />
      <ul aria-label="Cards" className="flex flex-col gap-0.5">
        {drives.length === 0 && (
          <Row icon={Chip} label="No card connected" current={view.kind === 'home'} onClick={() => onNavigate({ kind: 'home' })} />
        )}
        {drives.map((d) => (
          <Row
            key={d.id}
            icon={Chip}
            label={d.model || 'SD card'}
            current={view.kind === 'card' && view.driveId === d.id}
            detail={
              busyDriveId === d.id ? (
                <Spinner size={14} className="text-accent-line" />
              ) : (
                <span className="text-xs text-fg-3">{formatBytes(d.size)}</span>
              )
            }
            onClick={() => onNavigate({ kind: 'card', driveId: d.id })}
          />
        ))}
        <Row icon={Screen} label="NEXIQ Screen" disabled detail={<Badge>Coming soon</Badge>} />
      </ul>
      <ul aria-label="Library" className="flex flex-col gap-0.5 border-t border-line pt-3">
        <Row
          icon={Download}
          label="Saved software"
          current={view.kind === 'library'}
          detail={<span className="text-xs text-fg-3">{softwareCount}</span>}
          onClick={() => onNavigate({ kind: 'library' })}
        />
        <Row icon={Activity} label="Activity" current={view.kind === 'activity'} onClick={() => onNavigate({ kind: 'activity' })} />
      </ul>
      <p className="mt-auto flex items-center gap-2 border-t border-line px-2 pt-3 text-sm text-fg-2">
        <Icon icon={WifiOff} size={16} />
        {online}
      </p>
    </nav>
  )
}

type PageProps = {
  title: string
  badge?: ReactNode
  actions?: ReactNode
  status?: ReactNode
  statusEnd?: ReactNode
  children: ReactNode
}

/** Toolbar, content and status bar. The toolbar is the window's drag handle. */
export function Page({ title, badge, actions, status, statusEnd, children }: PageProps) {
  return (
    <div className="flex min-w-0 flex-1 flex-col">
      <header data-tauri-drag-region className="flex h-13 shrink-0 items-center gap-3 border-b border-line ps-5 pe-3">
        <h1 data-tauri-drag-region className="text-base font-semibold">
          {title}
        </h1>
        {badge}
        <span data-tauri-drag-region className="flex-1 self-stretch" />
        {actions}
      </header>
      <div className="flex min-h-0 flex-1 flex-col overflow-y-auto">{children}</div>
      <footer className="flex h-7 shrink-0 items-center gap-4 border-t border-line bg-surface px-4 text-xs text-fg-2">
        <span className="min-w-0 flex-1 truncate">{status}</span>
        {statusEnd}
      </footer>
    </div>
  )
}
