import { innerWidth, xScale, yScale, type Axis, type Plot, type Scale } from '../chartKit'
import { measured } from './exact'
import type { Series } from './types'

/** The pixels a name takes beside a chart: a line for the name and one for its figure. */
export const PITCH = 28

const ROOMY = 34

const HALF_LINE = PITCH / 4

/** How far outside the plot a name begins. */
export const NAME_GAP = 10

type Block = { count: number; sum: number }

/** Places for names that want to stand at these heights: in the same order, `pitch` apart, between `from` and `to`, each moved as little as that allows. */
export const spread = (wanted: readonly number[], pitch: number, from: number, to: number): number[] => {
  const height = (i: number): number => wanted[i] ?? 0
  const order = wanted.map((_, i) => i).toSorted((a, b) => height(a) - height(b) || a - b)
  const top = ({ count, sum }: Block): number =>
    Math.max(from, Math.min(sum / count, to - (count - 1) * pitch))
  const blocks: Block[] = []
  for (const i of order) {
    let block: Block = { count: 1, sum: height(i) }
    let above = blocks.at(-1)
    while (above && top(above) + above.count * pitch > top(block)) {
      blocks.pop()
      block = {
        count: above.count + block.count,
        sum: above.sum + block.sum - above.count * block.count * pitch,
      }
      above = blocks.at(-1)
    }
    blocks.push(block)
  }
  const places = blocks.flatMap((b) => Array.from({ length: b.count }, (_, k) => top(b) + k * pitch))
  const at = new Map(order.map((i, rank) => [i, places[rank] ?? from]))
  return wanted.map((_, i) => at.get(i) ?? from)
}

/** Where a line ends, the height its name stands at beside the plot, and the thin stroke from one to the other. */
export type LineEnd = { key: string; color: string; top: number; lead: string }

const px = (n: number): string => n.toFixed(1)

/** The ends of the lines of a chart, a name for each one beside the plot. */
export const lineEnds = (
  series: readonly Series[],
  { axis, size, plot, scale }: { axis: Axis; size: number; plot: Plot; scale: Scale },
): LineEnd[] => {
  const x = xScale(axis, plot)
  const y = yScale(scale.top, plot)
  const ends = series.map(({ values }) => {
    const last = values.findLastIndex(measured)
    return { x: x(axis.from + (last + 0.5) * size), y: y(values[last] ?? 0) }
  })
  const heights = spread(
    ends.map((e) => e.y),
    Math.min(ROOMY, Math.max(PITCH, (plot.h - PITCH) / Math.max(1, ends.length - 1))),
    HALF_LINE,
    plot.h - 3 * HALF_LINE,
  )
  return series.map(({ key, color }, i) => {
    const end = ends[i] ?? { x: 0, y: 0 }
    const height = heights[i] ?? 0
    const bend = Math.max(end.x, innerWidth(plot))
    return {
      key,
      color,
      top: height - HALF_LINE,
      lead: `M${px(end.x)},${px(end.y)}H${px(bend)}L${px(plot.w + NAME_GAP / 2)},${px(height)}`,
    }
  })
}
