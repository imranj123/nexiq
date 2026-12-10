// The shapes the Rust side sends (src-tauri/src). Field names are camelCase there too.

export type Board = 'pi3' | 'pi-zero2-w' | 'pi4' | 'pi5' | 'nexiq-screen'

export type Bus = 'usb' | 'sd' | 'disk-image' | 'other'

export type Drive = {
  id: string
  device: string
  model: string
  size: number
  bus: Bus
  removable: boolean
  internal: boolean
  system: boolean
  virtualDisk: boolean
  readOnly: boolean
}

export type ImageName = {
  version: string
  build: string
  board: Board
  osMajor: number
  channel: string
  compressed: boolean
}

export type LibraryEntry = {
  id: string
  name: ImageName | null
  fileSize: number
  fileSha256: string
  checksum: 'verified' | 'missing'
  imageLen: number
  imageSha256: string
  addedAt: number
}

export type Progress = { phase: 'writing' | 'verifying'; done: number; total: number }

export type Finished = { ok: boolean; cancelled: boolean; error: string | null }

export type ActivityItem = {
  at: number
  driveModel: string
  driveSize: number
  imageId: string
  board: Board
  result: 'ok' | 'failed' | 'cancelled'
  error: string | null
  imageSha256: string
  seconds: number
}

export type AppInfo = { version: string; platform: string; devDisks: boolean; preview?: boolean }

export type FlashRequest = {
  driveId: string
  driveModel: string
  driveSize: number
  imageId: string
  board: Board
  allowUnverified: boolean
}
