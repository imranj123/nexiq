import { useEffect, useState } from 'react'
import { Page } from '@/components/app/shell'
import { Empty, EmptyDescription, EmptyTitle } from '@/components/lime/ui/empty'
import { List, ListItem } from '@/components/lime/ui/list'
import { Status } from '@/components/lime/ui/status'
import { useApi } from '@/lib/api-context'
import { BOARD_LABEL, formatBytes, formatDuration, formatWhen } from '@/lib/format'
import type { ActivityItem } from '@/lib/types'

const RESULT = {
  ok: { status: 'done', label: 'Written and checked' },
  failed: { status: 'failed', label: 'Failed' },
  cancelled: { status: 'canceled', label: 'Stopped' },
} as const

export function ActivityScreen({ refreshKey }: { refreshKey: number }) {
  const api = useApi()
  const [items, setItems] = useState<ActivityItem[] | null>(null)
  useEffect(() => {
    void api.activityList().then(setItems)
  }, [api, refreshKey])

  return (
    <Page title="Activity" status="Kept on this computer" statusEnd={items ? `${items.length} entries` : null}>
      <main className="flex flex-col gap-4 p-7">
        {items && items.length === 0 && (
          <div className="rounded-panel bg-surface">
          <Empty>
            <EmptyTitle>Nothing written yet</EmptyTitle>
            <EmptyDescription>Each card Flasher writes is listed here, with what was written and how it went.</EmptyDescription>
          </Empty>
          </div>
        )}
        {items && items.length > 0 && (
          <List variant="grouped">
            {items.map((a) => (
              <ListItem
                key={`${a.at}-${a.imageId}`}
                title={`${a.driveModel || 'SD card'} · ${formatBytes(a.driveSize)}`}
                description={`${BOARD_LABEL[a.board]} · ${a.imageId} · ${formatDuration(a.seconds)}${a.error ? ` · ${a.error}` : ''}`}
                trailing={
                  <span className="flex flex-col items-end gap-0.5">
                    <Status status={RESULT[a.result].status} label={RESULT[a.result].label} />
                    <span className="text-xs text-fg-3">{formatWhen(a.at)}</span>
                  </span>
                }
              />
            ))}
          </List>
        )}
      </main>
    </Page>
  )
}
