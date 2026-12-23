import { useState, type CSSProperties, type PointerEvent, type ReactNode } from 'react'
import { Tooltip } from './Tooltip'

/** What a slot of a chart says: when it was, and what happened in it. */
export type SlotReading = { title: string; description?: string }

export type SlotTipProps = {
  slots: number
  marks?: 'inside' | 'edge-to-edge'
  whole: string
  read: (slot: number) => SlotReading
  className: string
  style?: CSSProperties
  children: (slot: number | null) => ReactNode
}

/** The slot at a share of the width: bars stand inside their slot, a line has its first and its last point on the edges. */
export const slotAt = (share: number, slots: number, marks: SlotTipProps['marks'] = 'inside'): number => {
  const slot = marks === 'inside' ? Math.floor(share * slots) : Math.round(share * (slots - 1))
  return Math.min(slots - 1, Math.max(0, slot))
}

/** A small chart cut in equal slots that reads out the one under the pointer; until then it says what it shows as a `whole`. The chart itself names it for a screen reader. */
export const SlotTip = ({
  slots,
  marks = 'inside',
  whole,
  read,
  className,
  style,
  children,
}: SlotTipProps) => {
  const [slot, setSlot] = useState<number | null>(null)
  const point = (e: PointerEvent<HTMLElement>): void => {
    const box = e.currentTarget.getBoundingClientRect()
    setSlot(slotAt((e.clientX - box.left) / Math.max(1, box.width), slots, marks))
  }
  return (
    <Tooltip {...(slot === null ? { title: whole } : read(slot))}>
      {(bind) => (
        <span
          {...bind}
          aria-description={undefined}
          className={className}
          style={style}
          onPointerEnter={(e) => {
            point(e)
            bind.onPointerEnter(e)
          }}
          onPointerMove={point}
        >
          {children(slot)}
        </span>
      )}
    </Tooltip>
  )
}
