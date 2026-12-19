import type { Tone } from './Badge'

export type SparkPoint = { value: number; tone: Tone; label: string }

const BAR = 6
const GAP = 2
const HEIGHT = 28
const MIN = 3
const MAX_SCALE = 2

export const Sparkline = ({ points, label }: { points: SparkPoint[]; label: string }) => {
  const max = Math.max(1, ...points.map((p) => p.value))
  const width = Math.max(1, points.length * (BAR + GAP) - GAP)
  return (
    <svg
      className="sparkline"
      viewBox={`0 0 ${width} ${HEIGHT}`}
      preserveAspectRatio="none"
      style={{ maxInlineSize: width * MAX_SCALE }}
      role="img"
      aria-label={label}
    >
      {points.map((p, i) => {
        const h = Math.max(MIN, (p.value / max) * HEIGHT)
        return (
          <rect
            key={i}
            className={`spark-bar tone-${p.tone}`}
            x={i * (BAR + GAP)}
            y={HEIGHT - h}
            width={BAR}
            height={h}
          >
            <title>{p.label}</title>
          </rect>
        )
      })}
    </svg>
  )
}
