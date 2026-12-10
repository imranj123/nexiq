import { useCallback, useEffect, useState } from 'react'
import { Page, Sidebar, type View } from '@/components/app/shell'
import { useToast } from '@/components/lime/ui/toast'
import { useApi } from '@/lib/api-context'
import type { AppInfo, Drive, LibraryEntry } from '@/lib/types'
import { ActivityScreen } from '@/screens/activity'
import { CardScreen } from '@/screens/card'
import { Home } from '@/screens/home'
import { LibraryScreen } from '@/screens/library'

const POLL_MS = 2000

export function App() {
  const api = useApi()
  const toast = useToast()
  const [info, setInfo] = useState<AppInfo | null>(null)
  const [drives, setDrives] = useState<Drive[]>([])
  const [library, setLibrary] = useState<LibraryEntry[]>([])
  const [view, setView] = useState<View>({ kind: 'home' })
  const [busyDrive, setBusyDrive] = useState<Drive | null>(null)
  const [adding, setAdding] = useState(false)
  const [activityKey, setActivityKey] = useState(0)

  useEffect(() => {
    void api.appInfo().then(setInfo)
    void api.libraryList().then(setLibrary)
  }, [api])

  // Cards come and go; poll, except while one is being written.
  useEffect(() => {
    let live = true
    const poll = () =>
      api
        .listDrives(false)
        .then((list) => live && setDrives(list))
        .catch(() => live && setDrives([]))
    void poll()
    const timer = setInterval(() => !busyDrive && void poll(), POLL_MS)
    return () => {
      live = false
      clearInterval(timer)
    }
  }, [api, busyDrive])

  // Open a card as soon as one appears; go home when the open card is removed.
  useEffect(() => {
    if (busyDrive) return
    if (view.kind === 'home' && drives.length > 0) setView({ kind: 'card', driveId: drives[0].id })
    if (view.kind === 'card' && !drives.some((d) => d.id === view.driveId)) setView({ kind: 'home' })
  }, [drives, view, busyDrive])

  const addSoftware = useCallback(async (): Promise<LibraryEntry | null> => {
    const path = await api.pickImage()
    if (!path) return null
    setAdding(true)
    try {
      const entry = await api.libraryImport(path)
      setLibrary(await api.libraryList())
      toast.show({ title: `Added ${entry.id}` })
      return entry
    } catch (e) {
      toast.show({ title: 'The software was not added', description: String(e) })
      return null
    } finally {
      setAdding(false)
    }
  }, [api, toast])

  const removeSoftware = useCallback(
    async (id: string) => {
      await api.libraryRemove(id)
      setLibrary(await api.libraryList())
    },
    [api],
  )

  const openDrive = view.kind === 'card' ? (busyDrive ?? drives.find((d) => d.id === view.driveId)) : undefined
  const setBusy = useCallback(
    (busy: boolean) => setBusyDrive(busy && openDrive ? openDrive : null),
    [openDrive],
  )
  const finished = useCallback(() => setActivityKey((k) => k + 1), [])

  const online = info?.preview ? 'Preview: no real cards' : 'Works without internet'

  return (
    <div className="app-chrome flex h-full bg-page text-fg">
      <Sidebar
        drives={drives}
        view={view}
        busyDriveId={busyDrive?.id ?? null}
        softwareCount={library.length}
        online={online}
        onNavigate={(v) => !busyDrive && setView(v)}
      />
      {view.kind === 'home' && (
        <Page title="Restore" status={`${library.length} saved · works offline`} statusEnd={info ? `NEXIQ Flasher ${info.version}` : null}>
          <Home />
        </Page>
      )}
      {view.kind === 'card' && openDrive && (
        <CardScreen
          key={openDrive.id}
          drive={openDrive}
          library={library}
          onAddSoftware={addSoftware}
          adding={adding}
          onBusyChange={setBusy}
          onFinished={finished}
          onEjected={() => {
            setDrives((list) => list.filter((d) => d.id !== openDrive.id))
            setView({ kind: 'home' })
          }}
        />
      )}
      {view.kind === 'library' && (
        <LibraryScreen library={library} adding={adding} onAdd={() => void addSoftware()} onRemove={(id) => void removeSoftware(id)} />
      )}
      {view.kind === 'activity' && <ActivityScreen refreshKey={activityKey} />}
    </div>
  )
}
