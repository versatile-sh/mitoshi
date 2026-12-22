import { pct } from '../lib/format'

export type ShareBarProps = { value: number; tone?: 'neutral' | 'danger' | 'warn' }

export const ShareBar = ({ value, tone = 'neutral' }: ShareBarProps) => {
  const v = Number.isFinite(value) ? Math.max(0, Math.min(100, value)) : 0
  return (
    <span className="share">
      <span className="share-track" aria-hidden>
        <span className={`share-fill tone-${tone}`} style={{ ['--fill' as string]: v / 100 }} />
      </span>
      <span className="share-value mono">{value > 0 ? pct(value) : ''}</span>
    </span>
  )
}
