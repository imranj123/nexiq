// One SD card, from choosing the software to an ejected, checked card.

import { useEffect, useReducer, useState } from 'react'
import { Page } from '@/components/app/shell'
import { CheckmarkFilled, DocumentAdd, Icon, Security, WarningFilled } from '@/components/lime/icon'
import {
  AlertDialog,
  AlertDialogClose,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from '@/components/lime/ui/alert-dialog'
import { Badge } from '@/components/lime/ui/badge'
import { Button } from '@/components/lime/ui/button'
import { Collapsible, CollapsibleContent, CollapsibleTrigger } from '@/components/lime/ui/collapsible'
import { Empty, EmptyActions, EmptyDescription, EmptyTitle } from '@/components/lime/ui/empty'
import { Progress } from '@/components/lime/ui/progress'
import { Radio, RadioGroup } from '@/components/lime/ui/radio'
import { Segmented, SegmentedItem } from '@/components/lime/ui/segmented'
import { Status } from '@/components/lime/ui/status'
import { useToast } from '@/components/lime/ui/toast'
import { useApi } from '@/lib/api-context'
import { flowReducer, initialFlow, overallShare } from '@/lib/flow'
import { BOARD_LABEL, PI_BOARDS, formatBytes, softwareDetail, softwareFor, softwareLabel } from '@/lib/format'
import type { Board, Drive, LibraryEntry } from '@/lib/types'

type Props = {
  drive: Drive
  library: LibraryEntry[]
  onAddSoftware: () => Promise<LibraryEntry | null>
  /** True while an image is being checked and copied into the library. */
  adding: boolean
  onBusyChange: (busy: boolean) => void
  onEjected: () => void
  onFinished: () => void
}

export function CardScreen({ drive, library, onAddSoftware, adding, onBusyChange, onEjected, onFinished }: Props) {
  const api = useApi()
  const toast = useToast()
  const [flow, dispatch] = useReducer(flowReducer, initialFlow)
  const [board, setBoard] = useState<Board>(() => startingBoard(library))
  const choices = softwareFor(board, library)
  const [imageId, setImageId] = useState<string | null>(null)
  const image = choices.find((e) => e.id === imageId) ?? choices[0] ?? null
  const [ejecting, setEjecting] = useState(false)

  const writing = flow.step === 'writing'
  useEffect(() => onBusyChange(writing), [writing, onBusyChange])

  useEffect(() => {
    let off: (() => void) | undefined
    let live = true
    api
      .subscribe({
        onProgress: (progress) => dispatch({ type: 'progress', progress }),
        onLog: (line) => dispatch({ type: 'log', line }),
        onFinished: (result) => {
          dispatch({ type: 'finished', result })
          onFinished()
        },
      })
      .then((unsubscribe) => (live ? (off = unsubscribe) : unsubscribe()))
    return () => {
      live = false
      off?.()
    }
  }, [api, onFinished])

  /** Adds an image and selects it, switching to the model it was built for. */
  async function addSoftware() {
    const added = await onAddSoftware()
    if (!added) return
    if (added.name && added.name.board !== 'nexiq-screen') setBoard(added.name.board)
    setImageId(added.id)
  }

  async function start() {
    if (!image) return
    rememberBoard(board)
    dispatch({ type: 'started' })
    try {
      await api.startFlash({
        driveId: drive.id,
        driveModel: drive.model,
        driveSize: drive.size,
        imageId: image.id,
        board,
        allowUnverified: image.checksum === 'missing',
      })
    } catch (e) {
      dispatch({ type: 'failed-to-start', error: String(e) })
    }
  }

  async function eject() {
    setEjecting(true)
    try {
      await api.ejectDrive(drive.id)
      toast.show({ title: `Ejected ${drive.model || 'the card'}` })
      onEjected()
    } catch (e) {
      toast.show({ title: 'The card could not be ejected', description: String(e) })
    } finally {
      setEjecting(false)
    }
  }

  const title = drive.model || 'SD card'
  const badge =
    flow.step === 'writing' ? (
      <Badge variant="accent">Writing</Badge>
    ) : flow.step === 'done' ? (
      <Badge variant="success">Ready</Badge>
    ) : flow.step === 'failed' || flow.step === 'cancelled' ? (
      <Badge variant="danger">Not usable</Badge>
    ) : (
      <Badge>{formatBytes(drive.size)}</Badge>
    )
  const status = `${formatBytes(drive.size)} card · ${drive.bus === 'usb' ? 'USB reader' : drive.bus === 'sd' ? 'SD slot' : 'Disk image'}`

  return (
    <Page
      title={title}
      badge={badge}
      status={status}
      statusEnd={<span className="font-mono">{drive.device}</span>}
      actions={
        writing ? (
          <Button variant="ghost" size="sm" pending={flow.cancelling} onClick={() => { dispatch({ type: 'cancel' }); void api.cancelFlash() }}>
            Stop writing
          </Button>
        ) : null
      }
    >
      {(flow.step === 'choose' || flow.step === 'confirm') && (
        <div className="flex min-h-0 flex-1">
          <div className="flex min-w-0 flex-1 flex-col">
          {/* Only the choices scroll; the action bar stays at the bottom like a desktop window.
              Choices are grouped lists with thin dividers, sized like a desktop app's, not web cards. */}
          <main className="flex min-h-0 flex-1 flex-col gap-6 overflow-y-auto px-6 py-5">
            <section className="flex flex-col gap-2">
              <h2 className="text-lg font-semibold">Which Raspberry Pi is this card for?</h2>
              <Segmented value={board} onValueChange={(v) => { setBoard(v as Board); setImageId(null) }} fill aria-label="Raspberry Pi model">
                {PI_BOARDS.map((b) => (
                  <SegmentedItem key={b} value={b}>
                    {BOARD_LABEL[b].replace('Raspberry ', '')}
                  </SegmentedItem>
                ))}
              </Segmented>
            </section>

            <section className="flex flex-col gap-2">
              <div className="flex items-center justify-between gap-3">
                <h2 className="text-lg font-semibold">Software</h2>
                <Button variant="ghost" size="sm" pending={adding} icon={<Icon icon={DocumentAdd} size={16} />} onClick={() => void addSoftware()}>
                  Add software
                </Button>
              </div>
              {adding && (
                <Status status="running" label="Checking the software and saving it on this computer. Large images take a minute." role="status" />
              )}
              {choices.length === 0 ? (
                <div className="rounded-panel bg-surface">
                  <Empty>
                    <EmptyTitle>No software for {BOARD_LABEL[board]} yet</EmptyTitle>
                    <EmptyDescription>
                      Add a NEXIQ OS image for this model. Put its SHA256SUMS file in the same folder so Flasher can check it.
                    </EmptyDescription>
                    <EmptyActions>
                      <Button variant="secondary" pending={adding} onClick={() => void addSoftware()}>Add software</Button>
                    </EmptyActions>
                  </Empty>
                </div>
              ) : (
                <RadioGroup
                  value={image?.id ?? ''}
                  onValueChange={(v) => setImageId(v as string)}
                  aria-label="Software"
                  className={LIST}
                >
                  {choices.map((e) => (
                    <label key={e.id} className={ROW}>
                      <Radio value={e.id} />
                      <span className="flex min-w-0 flex-1 flex-col">
                        <span className="truncate text-sm font-medium">{softwareLabel(e)}</span>
                        <span className="truncate text-xs text-fg-2">{softwareDetail(e)} · {formatBytes(e.imageLen)}</span>
                      </span>
                      {e.checksum === 'verified' ? <Badge variant="success">Checked</Badge> : <Badge variant="warn">Not verified</Badge>}
                    </label>
                  ))}
                </RadioGroup>
              )}
            </section>

            <section className="flex flex-col gap-2">
              <h2 className="text-lg font-semibold">What happens to the card</h2>
              <RadioGroup value="erase" aria-label="What happens to the card" className={LIST}>
                <label className={ROW}>
                  <Radio value="erase" />
                  <span className="flex min-w-0 flex-1 flex-col">
                    <span className="text-sm font-medium">Erase and write</span>
                    <span className="text-xs text-fg-2">Replaces everything; the screen is set up again afterwards.</span>
                  </span>
                </label>
                <label className={ROW}>
                  <Radio value="update" disabled />
                  <span className="flex min-w-0 flex-1 flex-col">
                    <span className="text-sm font-medium text-fg-disabled">Update and keep menus</span>
                    <span className="text-xs text-fg-2">Not available for SD cards yet.</span>
                  </span>
                </label>
              </RadioGroup>
            </section>
          </main>
            <div className="flex shrink-0 items-center justify-end gap-3 border-t border-line bg-surface px-7 py-3">
              <p className="flex flex-1 items-center gap-2 text-sm text-fg-2">
                <Icon icon={Security} size={16} className="text-success-text" />
                Every byte is read back and checked after writing.
              </p>
              <Button disabled={!image} onClick={() => dispatch({ type: 'confirm' })}>
                Erase and write
              </Button>
            </div>
          </div>
          <Details drive={drive} image={image} board={board} />
        </div>
      )}

      <AlertDialog open={flow.step === 'confirm'} onOpenChange={(open) => !open && dispatch({ type: 'back' })}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>Erase {title}?</AlertDialogTitle>
            <AlertDialogDescription>
              Everything on this {formatBytes(drive.size)} card is replaced with {image ? softwareLabel(image) : 'the software'} for{' '}
              {BOARD_LABEL[board]}. This cannot be undone.
            </AlertDialogDescription>
          </AlertDialogHeader>
          {image?.checksum === 'missing' && (
            <p className="flex items-start gap-2 rounded-field bg-warn-tint p-3 text-sm text-warn-text">
              <Icon icon={WarningFilled} size={16} className="mt-0.5" />
              This software has no checksum, so Flasher cannot tell whether it is the published file.
            </p>
          )}
          <AlertDialogFooter>
            <AlertDialogClose render={<Button variant="secondary" />}>Cancel</AlertDialogClose>
            <Button variant="destructive" onClick={() => void start()}>
              Erase and write
            </Button>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>

      {flow.step === 'writing' && <Writing flow={flow} />}
      {flow.step === 'done' && (
        <Outcome
          tone="done"
          title="Your card is ready"
          body="Flasher wrote the software and read it back to check it. Eject the card, put it in the Raspberry Pi and turn the screen on."
          log={flow.log}
          primary={<Button size="lg" pending={ejecting} onClick={() => void eject()}>Eject card</Button>}
          secondary={<Button variant="secondary" size="lg" onClick={() => dispatch({ type: 'reset' })}>Write it again</Button>}
        />
      )}
      {flow.step === 'failed' && (
        <Outcome
          tone="failed"
          title="The card was not written"
          body={`${flow.error} The card cannot be used until it is written again.`}
          log={flow.log}
          primary={<Button size="lg" onClick={() => dispatch({ type: 'reset' })}>Try again</Button>}
        />
      )}
      {flow.step === 'cancelled' && (
        <Outcome
          tone="failed"
          title="Writing stopped"
          body="The card was only partly written, so it cannot be used until it is written again."
          log={flow.log}
          primary={<Button size="lg" onClick={() => dispatch({ type: 'reset' })}>Write the card</Button>}
        />
      )}
    </Page>
  )
}

// Open on the model last written on this computer, then the model of the newest saved image.
// Remembering it is a convenience; if storage is unavailable the app still works.
const LAST_BOARD = 'nexiq-flasher.last-board'

function startingBoard(library: LibraryEntry[]): Board {
  try {
    const last = localStorage.getItem(LAST_BOARD) as Board | null
    if (last && PI_BOARDS.includes(last)) return last
  } catch {
    // no storage: fall through
  }
  const named = library.find((e) => e.name && e.name.board !== 'nexiq-screen')?.name?.board
  return named ?? 'pi4'
}

function rememberBoard(board: Board) {
  try {
    localStorage.setItem(LAST_BOARD, board)
  } catch {
    // no storage: nothing to remember
  }
}

// A grouped list: one bordered box, rows split by thin lines, the chosen row washed in lime.
const LIST = 'gap-0 overflow-hidden rounded-panel border border-line bg-surface'
const ROW = 'flex items-center gap-3 border-t border-line px-3 py-2 first:border-t-0 has-data-checked:bg-accent-wash'

function Details({ drive, image, board }: { drive: Drive; image: LibraryEntry | null; board: Board }) {
  const rows: [string, string][] = [
    ['Card', drive.model || 'SD card'],
    ['Size', formatBytes(drive.size)],
    ['Connected by', drive.bus === 'usb' ? 'USB reader' : drive.bus === 'sd' ? 'SD slot' : 'Disk image'],
    ['For', BOARD_LABEL[board]],
    ['Software', image ? softwareLabel(image) : 'None chosen'],
    ['Needs', image ? `${formatBytes(image.imageLen)} of ${formatBytes(drive.size)}` : 'Nothing yet'],
  ]
  return (
    <aside aria-label="Details" className="flex w-72 shrink-0 flex-col gap-1 overflow-y-auto border-s border-line bg-surface p-5">
      <h2 className="pb-2 text-lg font-semibold">Details</h2>
      <dl className="flex flex-col">
        {rows.map(([k, v]) => (
          <div key={k} className="flex flex-col gap-0.5 border-t border-line py-2.5">
            <dt className="text-sm text-fg-2">{k}</dt>
            <dd className="text-sm font-medium">{v}</dd>
          </div>
        ))}
      </dl>
    </aside>
  )
}

function Writing({ flow }: { flow: Extract<ReturnType<typeof flowReducer>, { step: 'writing' }> }) {
  const share = overallShare(flow.progress)
  const percent = Math.floor(share * 100)
  const phase = flow.progress?.phase
  const steps: { label: string; state: 'done' | 'running' | 'queued' }[] = [
    { label: 'Get permission to write the card', state: flow.progress ? 'done' : 'running' },
    { label: 'Write the software', state: phase === 'verifying' ? 'done' : phase === 'writing' ? 'running' : 'queued' },
    { label: 'Read the card back and check it', state: phase === 'verifying' ? 'running' : 'queued' },
  ]
  return (
    <main className="flex flex-1 flex-col gap-6 p-7">
      <div className="flex items-end gap-4">
        <span className="text-3xl font-semibold tracking-tight tabular-nums">{percent}%</span>
        <span className="pb-1 text-base text-fg-2">
          {flow.cancelling ? 'Stopping' : phase === 'verifying' ? 'Checking the card' : 'Writing the card'}
        </span>
      </div>
      <Progress value={percent} label="Writing the card" valueText={`${percent}% done`} />
      <ol className="flex flex-col gap-3">
        {steps.map((s) => (
          <li key={s.label}>
            <Status
              status={s.state === 'done' ? 'done' : s.state === 'running' ? 'running' : 'queued'}
              label={s.label}
              className={s.state === 'running' ? 'font-semibold text-fg' : undefined}
            />
          </li>
        ))}
      </ol>
      <p className="rounded-field bg-warn-tint p-3 text-sm text-warn-text">
        Leave the card in until Flasher says it is ready.
      </p>
      <Log lines={flow.log} defaultOpen />
    </main>
  )
}

function Outcome(props: { tone: 'done' | 'failed'; title: string; body: string; log: string[]; primary: React.ReactNode; secondary?: React.ReactNode }) {
  return (
    <main className="flex flex-1 flex-col items-center justify-center gap-5 p-7 text-center">
      <Icon
        icon={props.tone === 'done' ? CheckmarkFilled : WarningFilled}
        size={32}
        className={props.tone === 'done' ? 'text-success' : 'text-danger'}
      />
      <div className="flex max-w-md flex-col gap-2">
        <h2 className="text-2xl font-semibold tracking-tight">{props.title}</h2>
        <p className="text-sm text-fg-2">{props.body}</p>
      </div>
      <div className="flex gap-3">
        {props.secondary}
        {props.primary}
      </div>
      {props.log.length > 0 && (
        <div className="w-full max-w-xl text-start">
          <Log lines={props.log} />
        </div>
      )}
    </main>
  )
}

function Log({ lines, defaultOpen }: { lines: string[]; defaultOpen?: boolean }) {
  return (
    <Collapsible defaultOpen={defaultOpen}>
      <CollapsibleTrigger>Details for technicians</CollapsibleTrigger>
      <CollapsibleContent>
        <pre className="max-h-48 overflow-auto rounded-field bg-surface p-3 font-mono text-xs leading-normal whitespace-pre-wrap text-fg-2">
          {lines.join('\n') || 'Nothing yet'}
        </pre>
      </CollapsibleContent>
    </Collapsible>
  )
}
