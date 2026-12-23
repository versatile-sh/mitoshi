import type { Tone } from './Badge'
import { SlotTip } from './SlotTip'

export type SparkPoint = { value: number; tone: Tone; label: string }

const BAR = 6
const GAP = 2
const HEIGHT = 28
const MIN = 3
const MAX_SCALE = 2

/** One bar for each point, as tall as its value and in the colour of its tone; the one under the pointer says its label. */
export const Sparkline = ({ points, label }: { points: SparkPoint[]; label: string }) => {
  const max = Math.max(1, ...points.map((p) => p.value))
  const width = Math.max(1, points.length * (BAR + GAP) - GAP)
  return (
    <SlotTip
      className="sparkline"
      style={{ maxInlineSize: width * MAX_SCALE }}
      slots={points.length}
      whole={label}
      read={(i) => ({ title: points[i]?.label ?? label })}
    >
      {(at) => (
        <svg viewBox={`0 0 ${width} ${HEIGHT}`} preserveAspectRatio="none" role="img" aria-label={label}>
          {points.map((p, i) => {
            const h = Math.max(MIN, (p.value / max) * HEIGHT)
            return (
              <rect
                key={i}
                className={`spark-bar tone-${p.tone}${i === at ? ' is-at' : ''}`}
                x={i * (BAR + GAP)}
                y={HEIGHT - h}
                width={BAR}
                height={h}
              />
            )
          })}
        </svg>
      )}
    </SlotTip>
  )
}
