import { useRef } from 'react'
import type { Tone } from './Badge'
import { useShares } from './useShares'

export type RollupSegment = { tone: Tone; count: number; label: string }

export const RollupBar = ({ segments, label }: { segments: RollupSegment[]; label: string }) => {
  const bar = useRef<HTMLSpanElement>(null)
  const shown = segments.filter((s) => s.count > 0)
  useShares(
    bar,
    shown.map((s) => ({ key: s.label, value: s.count })),
  )
  return (
    <span className="rollup" role="img" aria-label={label} title={label} ref={bar}>
      {shown.map((s) => (
        <span key={s.label} className={`rollup-seg tone-${s.tone}`} style={{ flexGrow: s.count }} />
      ))}
    </span>
  )
}
