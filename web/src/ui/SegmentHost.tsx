import { useLayoutEffect, useRef, useState, type ReactNode } from 'react'
import { Select } from './Field'

export type SegmentChoice = { value: string; label: string }

export type SegmentHostProps = {
  label: string
  choices: SegmentChoice[]
  value: string
  onSelect: (value: string) => void
  children: ReactNode
}

/**
 * Holds a segmented control and a native select in one grid cell: when the segments no longer fit their room, the select takes over and the
 * segments stay hidden in place, so no option is ever cut off behind a scrollbar.
 */
export const SegmentHost = ({ label, choices, value, onSelect, children }: SegmentHostProps) => {
  const host = useRef<HTMLDivElement>(null)
  const [compact, setCompact] = useState(false)
  const key = choices.map((c) => c.label).join('\n')

  useLayoutEffect(
    function fitSegments() {
      const room = host.current
      const bar = room?.querySelector<HTMLElement>('.segmented')
      if (!room || !bar) return undefined
      const measure = () => setCompact(bar.scrollWidth > bar.clientWidth + 1)
      measure()
      const resize = new ResizeObserver(measure)
      resize.observe(room)
      return () => resize.disconnect()
    },
    [key],
  )

  return (
    <div ref={host} className={compact ? 'segmented-host is-compact' : 'segmented-host'}>
      {children}
      <span className="segmented-select">
        <Select
          aria-label={label}
          value={value}
          onChange={(e) => onSelect(e.target.value)}
          tabIndex={compact ? 0 : -1}
        >
          {choices.map((c) => (
            <option key={c.value} value={c.value}>
              {c.label}
            </option>
          ))}
        </Select>
      </span>
    </div>
  )
}
