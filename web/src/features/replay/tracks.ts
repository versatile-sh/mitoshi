/** A mark of a lane from one moment to another; a mark with a higher `tone` is drawn over one with a lower. */
export type Mark = { from: number; to: number; tone: number }

/** Where the marks of one tone stand in the height of their lane. */
export type Band = { y: number; h: number }

const LEAST_PX = 2
const GAP_PX = 1
const GAP_FROM_PX = 4

const columnOf = (at: number, total: number, columns: number): number =>
  Math.min(1, Math.max(0, at / total)) * columns

/** One SVG path for each tone of a lane `width` pixels wide: marks that touch become one, so a lane of thousands costs as much as a lane of ten. */
export const lanePaths = (
  marks: readonly Mark[],
  bands: readonly Band[],
  total: number,
  width: number,
): string[] => {
  const columns = Math.floor(width)
  if (columns < LEAST_PX) return bands.map(() => '')
  const edges = bands.map(() => new Int32Array(columns + 1))
  for (const m of marks) {
    const edge = edges[m.tone]
    if (!edge) continue
    const from = Math.min(columns - LEAST_PX, Math.floor(columnOf(m.from, total, columns)))
    const wide = Math.ceil(columnOf(m.to, total, columns)) - from
    const to = from + Math.max(LEAST_PX, wide >= GAP_FROM_PX ? wide - GAP_PX : wide)
    edge[from] = (edge[from] ?? 0) + 1
    edge[Math.min(columns, to)] = (edge[Math.min(columns, to)] ?? 0) - 1
  }
  return edges.map((edge, tone) => {
    const { y, h } = bands[tone] ?? { y: 0, h: 0 }
    let path = ''
    let depth = 0
    let begun = -1
    for (let x = 0; x <= columns; x += 1) {
      depth += edge[x] ?? 0
      const on = depth > 0 && x < columns
      if (on && begun === -1) begun = x
      if (on || begun === -1) continue
      path += `M${begun} ${y}H${x}V${y + h}H${begun}Z`
      begun = -1
    }
    return path
  })
}
