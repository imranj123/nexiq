// "Looking for a card": a microSD card sliding, contacts first, into a computer's card slot, with
// outlines pulsing from the slot and a light that comes on once it is in.
// Purely decorative (aria-hidden); the words beside it carry the meaning.

// The microSD outline: rounded corners and the notch on its right edge, contacts at the bottom.
const CARD = 'M4 0H32L36 4V22L33 25V30L36 33V60A4 4 0 0 1 32 64H4A4 4 0 0 1 0 60V4A4 4 0 0 1 4 0Z'
const CONTACTS = [5, 9.5, 14, 18.5, 23, 27.5]

export function LookingForCard() {
  const ring = 'absolute top-29 left-1/2 -ml-16 h-6 w-32 rounded-full border border-accent-line nx-ring'
  return (
    <div aria-hidden="true" className="relative flex h-48 w-84 flex-col items-center">
      <span className={ring} />
      <span className={`${ring} nx-ring-2`} />
      <span className={`${ring} nx-ring-3`} />

      {/* The card is clipped at the slot line, so it disappears into the computer. */}
      <div className="relative h-32 w-84 overflow-hidden">
        <svg viewBox="0 0 36 64" className="nx-insert absolute top-3 left-1/2 -ml-7 h-24 w-14">
          <path d={CARD} className="fill-ink" />
          <rect x="5" y="8" width="22" height="14" rx="2" className="fill-fg-2" opacity="0.35" />
          {CONTACTS.map((x) => (
            <rect key={x} x={x} y="50" width="3" height="10" rx="1" className="fill-accent-line" />
          ))}
        </svg>
      </div>

      {/* The side of the computer, with the slot along its top edge. */}
      <div className="relative h-12 w-60 rounded-panel border border-line bg-surface-2 shadow-card">
        <span className="absolute -top-1 left-1/2 -ml-10 h-2 w-20 rounded-full bg-scrim" />
        <span className="nx-led absolute end-4 bottom-3 size-1.5 rounded-full bg-accent-line" />
        <span className="absolute start-4 bottom-2.5 text-xs font-medium text-fg-3">SD</span>
      </div>
    </div>
  )
}

export function Dots() {
  return (
    <span aria-hidden="true" className="inline-flex gap-0.75">
      <span className="nx-dot size-1 rounded-full bg-current" />
      <span className="nx-dot nx-dot-2 size-1 rounded-full bg-current" />
      <span className="nx-dot nx-dot-3 size-1 rounded-full bg-current" />
    </span>
  )
}
