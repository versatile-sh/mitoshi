import { CHAR_PX, innerHeight, innerWidth, PAD_X, xScale, yScale, type AxisKind } from '../chartKit'
import { crisp } from '../keys'
import type { Scene } from '../scene'
import { exact } from './exact'
import type { SeriesLimit, SeriesMark } from './types'

const LABEL_ROOM = 14

/** A budget, a capacity or a target: one dashed line across the plot. Its name and number stand at the start, away from the end that a growing total reaches. */
export const LimitLine = ({
  limit,
  kind,
  scene,
  top,
}: {
  limit: SeriesLimit
  kind: AxisKind
  scene: Scene
  top: number
}) => {
  const y = crisp(yScale(top, scene.plot)(limit.value))
  const under = y - LABEL_ROOM < scene.base - innerHeight(scene.plot)
  return (
    <g className="ch-limit">
      <line x1={0} x2={scene.plot.w} y1={y} y2={y} />
      <text x={2} y={under ? y + LABEL_ROOM : y - 5}>
        {`${limit.label} ${exact(kind, limit.value)}`}
      </text>
    </g>
  )
}

type PlacedMark = { x: number; label: string; text: string | null }

/** Events in time order at their pixel, each named where the name has room before the next one. */
export const placeMarks = (marks: readonly SeriesMark[], scene: Scene): PlacedMark[] => {
  const x = xScale(scene.axis, scene.plot)
  const inside = marks
    .filter((m) => m.t >= scene.axis.from && m.t <= scene.axis.to)
    .toSorted((a, b) => a.t - b.t)
    .map((m) => ({ x: x(m.t), label: m.label }))
  const end = PAD_X + innerWidth(scene.plot)
  return inside.map((m, i) => {
    const room = (inside[i + 1]?.x ?? end) - m.x - 10
    return { x: m.x, label: m.label, text: m.label.length * CHAR_PX <= room ? m.label : null }
  })
}

/** Events on the time axis, a deploy or a change of a workflow, as fine lines from a pointer at the top. */
export const TimeMarks = ({ marks, scene }: { marks: readonly SeriesMark[]; scene: Scene }) => {
  const top = scene.base - innerHeight(scene.plot)
  return (
    <g className="ch-events">
      {placeMarks(marks, scene).map((m, i) => (
        <g key={i} style={{ transform: `translateX(${m.x.toFixed(1)}px)` }}>
          <line x1={0} x2={0} y1={top} y2={scene.base} />
          <path d={`M-4,${top - 6}h8l-4,6Z`} />
          {m.text ? (
            <text x={7} y={top + 3}>
              {m.text}
            </text>
          ) : null}
        </g>
      ))}
    </g>
  )
}
