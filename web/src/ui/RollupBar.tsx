import type { Tone } from './Badge'

export type RollupSegment = { tone: Tone; count: number; label: string }

export const RollupBar = ({ segments, label }: { segments: RollupSegment[]; label: string }) => (
  <span className="rollup" role="img" aria-label={label} title={label}>
    {segments
      .filter((s) => s.count > 0)
      .map((s) => (
        <span key={s.label} className={`rollup-seg tone-${s.tone}`} style={{ flexGrow: s.count }} />
      ))}
  </span>
)
