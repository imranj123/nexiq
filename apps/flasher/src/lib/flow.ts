// The restore flow for one card, as a reducer so every transition is tested (flow.test.ts).

import type { Board, Drive, Finished, Progress } from './types'

export type Flow =
  | { step: 'choose' }
  | { step: 'confirm' }
  | { step: 'writing'; progress: Progress | null; log: string[]; cancelling: boolean }
  | { step: 'done'; log: string[] }
  | { step: 'failed'; error: string; log: string[] }
  | { step: 'cancelled'; log: string[] }

export type FlowAction =
  | { type: 'confirm' }
  | { type: 'back' }
  | { type: 'started' }
  | { type: 'progress'; progress: Progress }
  | { type: 'log'; line: string }
  | { type: 'cancel' }
  | { type: 'finished'; result: Finished }
  | { type: 'failed-to-start'; error: string }
  | { type: 'reset' }

export const initialFlow: Flow = { step: 'choose' }

export function flowReducer(state: Flow, action: FlowAction): Flow {
  switch (action.type) {
    case 'confirm':
      return state.step === 'choose' ? { step: 'confirm' } : state
    case 'back':
      return state.step === 'confirm' ? { step: 'choose' } : state
    case 'started':
      return state.step === 'confirm' ? { step: 'writing', progress: null, log: [], cancelling: false } : state
    case 'progress':
      return state.step === 'writing' ? { ...state, progress: action.progress } : state
    case 'log':
      return state.step === 'writing' ? { ...state, log: [...state.log, action.line] } : state
    case 'cancel':
      return state.step === 'writing' ? { ...state, cancelling: true } : state
    case 'finished': {
      if (state.step !== 'writing') return state
      const { ok, cancelled, error } = action.result
      if (ok) return { step: 'done', log: state.log }
      if (cancelled) return { step: 'cancelled', log: state.log }
      return { step: 'failed', error: error ?? 'The card could not be written.', log: state.log }
    }
    case 'failed-to-start':
      return { step: 'failed', error: action.error, log: [] }
    case 'reset':
      return initialFlow
  }
}

/** Share of the whole job done: writing is the first half, reading back the second. */
export function overallShare(p: Progress | null): number {
  if (!p || p.total === 0) return 0
  const part = p.done / p.total
  return p.phase === 'writing' ? part / 2 : 0.5 + part / 2
}

/** A card the person chose earlier is still the same card if its id, model and size still match. */
export function sameCard(a: Drive, b: Drive): boolean {
  return a.id === b.id && a.model === b.model && a.size === b.size
}

/** The model to preselect: the one the newest matching image was built for, else Pi 4. */
export function defaultBoard(boards: Board[]): Board {
  return boards[0] ?? 'pi4'
}
