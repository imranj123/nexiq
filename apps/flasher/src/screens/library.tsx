import { Page } from '@/components/app/shell'
import { DocumentAdd, Icon } from '@/components/lime/icon'
import { Badge } from '@/components/lime/ui/badge'
import { Button } from '@/components/lime/ui/button'
import { Empty, EmptyActions, EmptyDescription, EmptyTitle } from '@/components/lime/ui/empty'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/lime/ui/table'
import { formatBytes, formatWhen, softwareDetail, softwareLabel } from '@/lib/format'
import type { LibraryEntry } from '@/lib/types'

type Props = {
  library: LibraryEntry[]
  adding: boolean
  onAdd: () => void
  onRemove: (id: string) => void
}

export function LibraryScreen({ library, adding, onAdd, onRemove }: Props) {
  const total = library.reduce((sum, e) => sum + e.fileSize, 0)
  return (
    <Page
      title="Saved software"
      actions={
        <Button variant="secondary" size="sm" pending={adding} icon={<Icon icon={DocumentAdd} size={16} />} onClick={onAdd}>
          Add software
        </Button>
      }
      status={`${library.length} ${library.length === 1 ? 'image' : 'images'} · ${formatBytes(total)} on this computer`}
      statusEnd="Works offline"
    >
      <main className="flex flex-col gap-4 p-7">
        <p className="max-w-2xl text-sm text-fg-2">
          Software saved here lets you write cards with no internet. Download NEXIQ OS from the release page with its
          SHA256SUMS file, then add the image. Flasher checks it against that file.
        </p>
        {library.length === 0 ? (
          <div className="rounded-panel bg-surface">
          <Empty>
            <EmptyTitle>No software saved yet</EmptyTitle>
            <EmptyDescription>Add a NEXIQ OS image (.img.xz) to write cards with it.</EmptyDescription>
            <EmptyActions>
              <Button onClick={onAdd} pending={adding}>Add software</Button>
            </EmptyActions>
          </Empty>
          </div>
        ) : (
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>Software</TableHead>
                <TableHead>For</TableHead>
                <TableHead>Check</TableHead>
                <TableHead className="text-end">Size on card</TableHead>
                <TableHead className="text-end">Added</TableHead>
                <TableHead>
                  <span className="sr-only">Actions</span>
                </TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {library.map((e) => (
                <TableRow key={e.id}>
                  <TableCell>
                    <span className="flex flex-col">
                      <span className="font-medium">{softwareLabel(e)}</span>
                      <span className="font-mono text-xs text-fg-3">{e.id}</span>
                    </span>
                  </TableCell>
                  <TableCell>{softwareDetail(e)}</TableCell>
                  <TableCell>
                    {e.checksum === 'verified' ? <Badge variant="success">Checked</Badge> : <Badge variant="warn">Not verified</Badge>}
                  </TableCell>
                  <TableCell className="text-end tabular-nums">{formatBytes(e.imageLen)}</TableCell>
                  <TableCell className="text-end">{formatWhen(e.addedAt)}</TableCell>
                  <TableCell className="text-end">
                    <Button variant="ghost" size="sm" onClick={() => onRemove(e.id)} aria-label={`Remove ${softwareLabel(e)}`}>
                      Remove
                    </Button>
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        )}
      </main>
    </Page>
  )
}
