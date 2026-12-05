// The UI's only way to reach the Rust side. Outside Tauri (a browser, Vitest) a preview stands in, with one
// pretend card and a pretend write, so screens can be built and tested without hardware.

import type { ActivityItem, AppInfo, Drive, Finished, FlashRequest, LibraryEntry, Progress } from './types'

export type FlashEvents = {
  onProgress: (p: Progress) => void
  onLog: (line: string) => void
  onFinished: (f: Finished) => void
}

export interface Api {
  appInfo(): Promise<AppInfo>
  listDrives(showLarge: boolean): Promise<Drive[]>
  libraryList(): Promise<LibraryEntry[]>
  /** Opens the system file picker; resolves to null when the person cancels. */
  pickImage(): Promise<string | null>
  libraryImport(path: string): Promise<LibraryEntry>
  libraryRemove(id: string): Promise<void>
  startFlash(req: FlashRequest): Promise<void>
  cancelFlash(): Promise<void>
  ejectDrive(driveId: string): Promise<void>
  activityList(): Promise<ActivityItem[]>
  /** Subscribes to a write's events; returns the unsubscribe. */
  subscribe(events: FlashEvents): Promise<() => void>
}

function inTauri(): boolean {
  return typeof window !== 'undefined' && '__TAURI_INTERNALS__' in window
}

async function tauriApi(): Promise<Api> {
  const { invoke } = await import('@tauri-apps/api/core')
  const { listen } = await import('@tauri-apps/api/event')
  const { open } = await import('@tauri-apps/plugin-dialog')
  return {
    appInfo: () => invoke('app_info'),
    listDrives: (showLarge) => invoke('list_drives', { showLarge }),
    libraryList: () => invoke('library_list'),
    pickImage: async () => {
      const path = await open({
        multiple: false,
        directory: false,
        title: 'Add NEXIQ OS software',
        filters: [{ name: 'NEXIQ OS image', extensions: ['xz', 'img'] }],
      })
      return typeof path === 'string' ? path : null
    },
    libraryImport: (path) => invoke('library_import', { path }),
    libraryRemove: (id) => invoke('library_remove', { id }),
    startFlash: (req) => invoke('start_flash', { req }),
    cancelFlash: () => invoke('cancel_flash'),
    ejectDrive: (driveId) => invoke('eject_drive', { driveId }),
    activityList: () => invoke('activity_list'),
    subscribe: async ({ onProgress, onLog, onFinished }) => {
      const offs = await Promise.all([
        listen<Progress>('flash-progress', (e) => onProgress(e.payload)),
        listen<string>('flash-log', (e) => onLog(e.payload)),
        listen<Finished>('flash-finished', (e) => onFinished(e.payload)),
      ])
      return () => offs.forEach((off) => off())
    },
  }
}

const PREVIEW_CARD: Drive = {
  id: 'disk4',
  device: '/dev/rdisk4',
  model: 'SD Card Reader',
  size: 31_914_983_424,
  bus: 'sd',
  removable: true,
  internal: false,
  system: false,
  virtualDisk: false,
  readOnly: false,
}

const PREVIEW_IMAGE: LibraryEntry = {
  id: 'nexiq-os-1.0.0-rpi4_64_os1-stable.img.xz',
  name: { version: '1.0.0', build: 'rpi4_64_os1', board: 'pi4', osMajor: 1, channel: 'stable', compressed: true },
  fileSize: 612_400_128,
  fileSha256: '9f2c4e1a7b0d3c5e8f6a1b2c3d4e5f60718293a4b5c6d7e8f9a0b1c2d3e4f5a6',
  checksum: 'verified',
  imageLen: 2_755_657_728,
  imageSha256: '4b1d0e6c2a9f8e7d6c5b4a3928170615f4e3d2c1b0a99887766554433221100f',
  addedAt: Math.floor(Date.now() / 1000) - 86_400,
}

/** A stand-in for the browser and for tests. `cardPresent` lets a test plug and unplug the card. */
export function previewApi(opts: { cardPresent?: boolean; tickMs?: number } = {}): Api & { setCard(present: boolean): void } {
  let cardPresent = opts.cardPresent ?? true
  let library: LibraryEntry[] = [PREVIEW_IMAGE]
  const activity: ActivityItem[] = []
  let listeners: FlashEvents | null = null
  let timer: ReturnType<typeof setInterval> | null = null
  const tick = opts.tickMs ?? 60

  return {
    setCard: (present) => {
      cardPresent = present
    },
    appInfo: async () => ({ version: '0.1.0', platform: 'browser', devDisks: false, preview: true }),
    listDrives: async () => (cardPresent ? [PREVIEW_CARD] : []),
    libraryList: async () => library,
    pickImage: async () => null,
    libraryImport: async () => PREVIEW_IMAGE,
    libraryRemove: async (id) => {
      library = library.filter((e) => e.id !== id)
    },
    startFlash: async (req) => {
      const entry = library.find((e) => e.id === req.imageId)
      if (!entry) throw new Error('That image is not in the library')
      const total = entry.imageLen
      let done = 0
      let phase: Progress['phase'] = 'writing'
      const started = Date.now()
      listeners?.onLog(`card     ${req.driveModel} · ${req.driveSize} bytes`)
      listeners?.onLog('write    started')
      timer = setInterval(() => {
        done = Math.min(total, done + total / 20)
        listeners?.onProgress({ phase, done, total })
        if (done < total) return
        if (phase === 'writing') {
          phase = 'verifying'
          done = 0
          listeners?.onLog('verify   started')
          return
        }
        if (timer) clearInterval(timer)
        listeners?.onLog('verify   read back matches the software')
        activity.unshift({
          at: Math.floor(Date.now() / 1000),
          driveModel: req.driveModel,
          driveSize: req.driveSize,
          imageId: req.imageId,
          board: req.board,
          result: 'ok',
          error: null,
          imageSha256: entry.imageSha256,
          seconds: Math.round((Date.now() - started) / 1000),
        })
        listeners?.onFinished({ ok: true, cancelled: false, error: null })
      }, tick)
    },
    cancelFlash: async () => {
      if (timer) clearInterval(timer)
      listeners?.onFinished({ ok: false, cancelled: true, error: null })
    },
    ejectDrive: async () => {
      cardPresent = false
    },
    activityList: async () => activity,
    subscribe: async (events) => {
      listeners = events
      return () => {
        if (listeners === events) listeners = null
      }
    },
  }
}

let current: Promise<Api> | null = null

export function api(): Promise<Api> {
  // In the browser preview, ?nocard starts on the empty "Put in an SD card" screen.
  current ??= inTauri()
    ? tauriApi()
    : Promise.resolve(previewApi({ cardPresent: !new URLSearchParams(location.search).has('nocard') }))
  return current
}
