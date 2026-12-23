import { useEffect, useRef, useState, type ReactNode } from 'react'
import { flushSync } from 'react-dom'
import { Picker } from './Picker'

export type SegmentChoice = { value: string; label: string }

export type SegmentHostProps = {
  label: string
  choices: SegmentChoice[]
  value: string
  onSelect: (value: string) => void
  children: ReactNode
}

/**
 * Holds a segmented control and a picker in one grid cell: when the segments no longer fit their room, the picker takes over and the
 * segments stay hidden in place, so no option is ever cut off behind a scrollbar. It looks at the room right after the browser has laid it out, so
 * the check costs no layout of its own.
 */
export const SegmentHost = ({ label, choices, value, onSelect, children }: SegmentHostProps) => {
  const host = useRef<HTMLDivElement>(null)
  const [compact, setCompact] = useState(false)
  const key = choices.map((c) => c.label).join('\n')
  const chosen = choices.find((c) => c.value === value)?.label ?? ''

  useEffect(
    function fitSegments() {
      const room = host.current
      const bar = room?.querySelector<HTMLElement>('.segmented')
      if (!room || !bar) return undefined
      let was: boolean | null = null
      const resize = new ResizeObserver(() => {
        const next = bar.scrollWidth > bar.clientWidth + 1
        if (next === was) return
        was = next
        flushSync(() => setCompact(next))
      })
      resize.observe(room)
      return () => resize.disconnect()
    },
    [key],
  )

  return (
    <div ref={host} className={compact ? 'segmented-host is-compact' : 'segmented-host'}>
      {children}
      {compact ? (
        <span className="segmented-picker">
          <Picker
            label={label}
            triggerName={`${label}: ${chosen}`}
            triggerClassName="chip-btn"
            trigger={<span className="chip-value">{chosen}</span>}
            options={choices.map((c) => ({ value: c.value, text: c.label }))}
            value={value}
            onSelect={onSelect}
          />
        </span>
      ) : null}
    </div>
  )
}
