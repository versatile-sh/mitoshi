import { pct } from '../lib/format'

/** `text` stands for the percentage where the count behind the share says more. */
export type ShareBarProps = { value: number; tone?: 'neutral' | 'danger' | 'warn'; text?: string }

export const ShareBar = ({ value, tone = 'neutral', text }: ShareBarProps) => {
  const v = Number.isFinite(value) ? Math.max(0, Math.min(100, value)) : 0
  return (
    <span className="share">
      <span className="share-track" aria-hidden>
        <span className={`share-fill tone-${tone}`} style={{ ['--fill' as string]: v / 100 }} />
      </span>
      <span className="share-value mono">{text ?? (value > 0 ? pct(value) : '')}</span>
    </span>
  )
}
