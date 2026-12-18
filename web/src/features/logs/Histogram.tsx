import { timeOfDay, type Bucket } from './derive'

const H = 72

export const Histogram = ({ buckets, total }: { buckets: Bucket[]; total: number }) => {
  const max = Math.max(1, ...buckets.map((b) => b.total))
  const first = buckets[0]
  const last = buckets[buckets.length - 1]
  const mid = buckets[Math.floor(buckets.length / 2)]
  return (
    <figure className="logs-hist">
      <svg
        viewBox={`0 0 ${buckets.length * 10} ${H}`}
        preserveAspectRatio="none"
        role="img"
        aria-label={`${total} matching lines over time`}
      >
        {buckets.map((b, i) => {
          const h = b.total === 0 ? 0 : Math.max(2, (b.total / max) * (H - 4))
          const eh = b.total === 0 ? 0 : (b.errors / b.total) * h
          return (
            <g key={b.from}>
              <rect className="hist-hit" x={i * 10} y={0} width={10} height={H}>
                <title>
                  {`${timeOfDay(b.from, true)} to ${timeOfDay(b.to, true)}: ${b.total} lines, ${b.errors} errors`}
                </title>
              </rect>
              <rect className="hist-bar" x={i * 10 + 1} y={H - h} width={8} height={h - eh} rx={1} />
              <rect className="hist-bar hist-err" x={i * 10 + 1} y={H - eh} width={8} height={eh} rx={1} />
            </g>
          )
        })}
      </svg>
      <figcaption className="logs-axis mono">
        <span>{first ? timeOfDay(first.from, false) : ''}</span>
        <span>{mid ? timeOfDay(mid.from, false) : ''}</span>
        <span>{last ? timeOfDay(last.to, false) : ''}</span>
      </figcaption>
    </figure>
  )
}
