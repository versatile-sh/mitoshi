export type SparklineProps = {
  values: number[]
  mark?: number
  label: string
  tone?: 'neutral' | 'ok' | 'warn' | 'danger'
}

const H = 24

export const Sparkline = ({ values, mark, label, tone = 'neutral' }: SparklineProps) => {
  if (values.length < 2) return null
  const lo = Math.min(...values)
  const span = Math.max(...values) - lo || 1
  const x = (i: number) => (i / (values.length - 1)) * 100
  const y = (v: number) => H - 2 - ((v - lo) / span) * (H - 4)
  const line = values.map((v, i) => `${i ? 'L' : 'M'}${x(i).toFixed(2)},${y(v).toFixed(2)}`).join('')
  return (
    <svg
      className={`spark tone-${tone}`}
      viewBox={`0 0 100 ${H}`}
      preserveAspectRatio="none"
      role="img"
      aria-label={label}
    >
      <path className="spark-area" d={`${line}L100,${H}L0,${H}Z`} />
      <path className="spark-line" d={line} />
      {mark !== undefined ? <line className="spark-mark" x1={x(mark)} x2={x(mark)} y1={0} y2={H} /> : null}
    </svg>
  )
}
