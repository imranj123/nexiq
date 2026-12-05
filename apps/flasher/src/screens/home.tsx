import { useState } from 'react'
import { Dots, LookingForCard } from '@/components/app/looking'
import { Badge } from '@/components/lime/ui/badge'
import { Button } from '@/components/lime/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/lime/ui/dialog'
import { Segmented, SegmentedItem } from '@/components/lime/ui/segmented'

const PI_STEPS = [
  { title: 'Turn the screen off and take out its SD card', hint: 'The card slot is on the underside of the Pi.' },
  { title: 'Put the card into this computer', hint: 'Use a USB card reader if there is no SD slot.' },
  { title: 'Choose the Pi model and the software', hint: 'The card appears in the sidebar when Flasher finds it.' },
  { title: 'Put the card back and turn the screen on', hint: 'The screen starts fresh and asks to be set up again.' },
]

function ConnectDialog({ open, onOpenChange }: { open: boolean; onOpenChange: (open: boolean) => void }) {
  const [tab, setTab] = useState('pi')
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent size="lg">
        <DialogHeader>
          <DialogTitle>Connect your screen</DialogTitle>
          <DialogDescription>Pick the kind of screen you have.</DialogDescription>
        </DialogHeader>
        <Segmented value={tab} onValueChange={setTab} fill aria-label="Kind of screen">
          <SegmentedItem value="pi">Raspberry Pi 3, 4 or 5</SegmentedItem>
          <SegmentedItem value="nexiq">NEXIQ Screen</SegmentedItem>
        </Segmented>
        {tab === 'pi' ? (
          <ol className="flex flex-col gap-4">
            {PI_STEPS.map((s, i) => (
              <li key={s.title} className="flex gap-3">
                <span className="flex size-6 shrink-0 items-center justify-center rounded-full bg-surface-2 text-sm font-semibold">
                  {i + 1}
                </span>
                <span className="flex flex-col gap-0.5 pt-0.5">
                  <span className="text-sm font-semibold">{s.title}</span>
                  <span className="text-sm text-fg-2">{s.hint}</span>
                </span>
              </li>
            ))}
          </ol>
        ) : (
          <div className="flex flex-col items-start gap-2 rounded-panel bg-surface p-5">
            <Badge variant="accent">Coming soon</Badge>
            <p className="text-sm text-fg-2">
              Flasher will restore NEXIQ Screen over a USB-C cable once the hardware ships. For now it writes Raspberry Pi
              SD cards.
            </p>
          </div>
        )}
      </DialogContent>
    </Dialog>
  )
}

export function Home() {
  const [open, setOpen] = useState(false)
  return (
    <main className="flex flex-1 flex-col items-center justify-center gap-5 p-6 text-center">
      <LookingForCard />
      <div className="flex flex-col items-center gap-2">
        <h2 className="text-2xl font-semibold tracking-tight">Put in an SD card</h2>
        <p className="max-w-md text-sm text-fg-2">
          Take the card out of the Raspberry Pi and put it into this computer. It appears in the sidebar when Flasher finds
          it. No internet needed.
        </p>
        <p role="status" className="mt-1 inline-flex items-center gap-1.5 text-sm font-medium text-fg-2">
          Looking for cards <Dots />
        </p>
      </div>
      <Button onClick={() => setOpen(true)}>Show me how</Button>
      <p className="text-sm text-fg-2">Screen still turns on? Update it from the NEXIQ app instead. It keeps everything.</p>
      <ConnectDialog open={open} onOpenChange={setOpen} />
    </main>
  )
}
