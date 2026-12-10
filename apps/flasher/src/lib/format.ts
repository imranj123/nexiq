import type { Board, LibraryEntry } from './types'

/** Decimal units, as Finder and Explorer label card sizes ("32 GB"). */
export function formatBytes(bytes: number): string {
  const units = ['bytes', 'KB', 'MB', 'GB', 'TB']
  let value = bytes
  let i = 0
  while (value >= 1000 && i < units.length - 1) {
    value /= 1000
    i++
  }
  if (i === 0) return `${bytes} bytes`
  return `${value >= 100 ? Math.round(value) : value.toFixed(1)} ${units[i]}`
}

export const BOARD_LABEL: Record<Board, string> = {
  pi3: 'Raspberry Pi 3',
  'pi-zero2-w': 'Raspberry Pi Zero 2 W',
  pi4: 'Raspberry Pi 4',
  pi5: 'Raspberry Pi 5',
  'nexiq-screen': 'NEXIQ Screen',
}

/** The boards v1 can write, in the order the model picker shows them. */
export const PI_BOARDS: Board[] = ['pi3', 'pi-zero2-w', 'pi4', 'pi5']

export function softwareLabel(entry: LibraryEntry): string {
  if (!entry.name) return entry.id
  const { osMajor, version } = entry.name
  // Local builds are numbered by the OS alone (nexiq-os-1-pi3bplus-…): show "NEXIQ OS 1", not "NEXIQ OS 1 · 1".
  return version === String(osMajor) ? `NEXIQ OS ${osMajor}` : `NEXIQ OS ${osMajor} · ${version}`
}

export function softwareDetail(entry: LibraryEntry): string {
  if (!entry.name) return 'Custom image'
  const channel = entry.name.channel[0].toUpperCase() + entry.name.channel.slice(1)
  return `${BOARD_LABEL[entry.name.board]} · ${channel}`
}

/** Images for a board: those named for it, plus custom images that could be for anything. */
export function softwareFor(board: Board, entries: LibraryEntry[]): LibraryEntry[] {
  return entries.filter((e) => !e.name || e.name.board === board)
}

export function formatDuration(seconds: number): string {
  if (seconds < 60) return `${seconds} s`
  const m = Math.floor(seconds / 60)
  const s = seconds % 60
  return s ? `${m} min ${s} s` : `${m} min`
}

export function formatWhen(unixSeconds: number, now = Date.now()): string {
  const date = new Date(unixSeconds * 1000)
  const sameDay = new Date(now).toDateString() === date.toDateString()
  return sameDay
    ? date.toLocaleTimeString(undefined, { hour: 'numeric', minute: '2-digit' })
    : date.toLocaleDateString(undefined, { day: 'numeric', month: 'short', year: 'numeric' })
}
