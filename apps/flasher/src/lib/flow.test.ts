import { describe, expect, it } from 'vitest'
import { flowReducer, initialFlow, overallShare, sameCard, type Flow } from './flow'
import { formatBytes, softwareFor } from './format'
import type { Drive, LibraryEntry } from './types'

const writing: Flow = { step: 'writing', progress: null, log: [], cancelling: false }

describe('flowReducer', () => {
  it('goes choose → confirm → writing → done', () => {
    let s = flowReducer(initialFlow, { type: 'confirm' })
    expect(s.step).toBe('confirm')
    s = flowReducer(s, { type: 'started' })
    expect(s.step).toBe('writing')
    s = flowReducer(s, { type: 'log', line: 'write    started' })
    s = flowReducer(s, { type: 'finished', result: { ok: true, cancelled: false, error: null } })
    expect(s).toEqual({ step: 'done', log: ['write    started'] })
  })

  it('backs out of the confirmation without writing', () => {
    const s = flowReducer({ step: 'confirm' }, { type: 'back' })
    expect(s.step).toBe('choose')
  })

  it('cannot start writing without a confirmation', () => {
    expect(flowReducer(initialFlow, { type: 'started' })).toBe(initialFlow)
  })

  it('reports failure with the reason', () => {
    const s = flowReducer(writing, { type: 'finished', result: { ok: false, cancelled: false, error: 'read back differs' } })
    expect(s).toEqual({ step: 'failed', error: 'read back differs', log: [] })
  })

  it('reports a cancelled write as cancelled, never as done', () => {
    let s = flowReducer(writing, { type: 'cancel' })
    expect(s).toMatchObject({ step: 'writing', cancelling: true })
    s = flowReducer(s, { type: 'finished', result: { ok: false, cancelled: true, error: null } })
    expect(s.step).toBe('cancelled')
  })

  it('ignores progress outside a write', () => {
    const p = { phase: 'writing' as const, done: 1, total: 2 }
    expect(flowReducer(initialFlow, { type: 'progress', progress: p })).toBe(initialFlow)
  })
})

describe('overallShare', () => {
  it('counts writing as the first half and verifying as the second', () => {
    expect(overallShare(null)).toBe(0)
    expect(overallShare({ phase: 'writing', done: 50, total: 100 })).toBe(0.25)
    expect(overallShare({ phase: 'verifying', done: 50, total: 100 })).toBe(0.75)
    expect(overallShare({ phase: 'verifying', done: 100, total: 100 })).toBe(1)
  })
})

describe('sameCard', () => {
  const card: Drive = {
    id: 'disk4', device: '/dev/rdisk4', model: 'SD Card Reader', size: 32e9, bus: 'sd',
    removable: true, internal: false, system: false, virtualDisk: false, readOnly: false,
  }
  it('treats a different size under the same id as a different card', () => {
    expect(sameCard(card, { ...card })).toBe(true)
    expect(sameCard(card, { ...card, size: 64e9 })).toBe(false)
  })
})

describe('format', () => {
  it('labels sizes like Finder does', () => {
    expect(formatBytes(31_914_983_424)).toBe('31.9 GB')
    expect(formatBytes(2_755_657_728)).toBe('2.8 GB')
    expect(formatBytes(512)).toBe('512 bytes')
  })

  it('offers only software for the chosen model, plus custom images', () => {
    const base = { fileSize: 1, fileSha256: '', checksum: 'verified' as const, imageLen: 1, imageSha256: '', addedAt: 0 }
    const entries: LibraryEntry[] = [
      { ...base, id: 'a', name: { version: '1.0.0', build: 'rpi4_64_os1', board: 'pi4', osMajor: 1, channel: 'stable', compressed: true } },
      { ...base, id: 'b', name: { version: '1.0.0', build: 'rpi5_os1', board: 'pi5', osMajor: 1, channel: 'stable', compressed: true } },
      { ...base, id: 'c', name: null, checksum: 'missing' },
    ]
    expect(softwareFor('pi4', entries).map((e) => e.id)).toEqual(['a', 'c'])
  })
})
