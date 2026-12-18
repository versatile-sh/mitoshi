export type MeterProps = {
  value: number
  label: string
  tone?: 'accent' | 'ok' | 'warn' | 'danger' | 'neutral'
  indeterminate?: boolean
  marker?: number
}

export const Meter = ({ value, label, tone = 'accent', indeterminate, marker }: MeterProps) => {
  const v = Math.max(0, Math.min(100, value))
  return (
    <span
      className={`meter tone-${tone}${indeterminate ? ' is-indeterminate' : ''}`}
      role="progressbar"
      aria-label={label}
      aria-valuemin={0}
      aria-valuemax={100}
      aria-valuenow={indeterminate ? undefined : Math.round(v)}
    >
      <span className="meter-fill" style={indeterminate ? undefined : { ['--fill' as string]: v / 100 }} />
      {marker !== undefined ? (
        <span className="meter-marker" style={{ insetInlineStart: `${Math.min(100, marker)}%` }} />
      ) : null}
    </span>
  )
}
