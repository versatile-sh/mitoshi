export type Box = { x: number; y: number; w: number; h: number }

const worst = (row: readonly number[], sum: number, side: number): number => {
  const depth = sum / side
  return row.reduce((m, a) => {
    const len = a / depth
    return Math.max(m, len / depth, depth / len)
  }, 0)
}

/** Boxes that fill `into`, one per value and as large as its share, kept as close to square as they go; values must be positive and largest first. */
export const squarify = (values: readonly number[], into: Box): Box[] => {
  const total = values.reduce((a, b) => a + b, 0)
  if (total <= 0 || into.w <= 0 || into.h <= 0)
    return values.map(() => ({ x: into.x, y: into.y, w: 0, h: 0 }))
  const scale = (into.w * into.h) / total
  const areas = values.map((v) => v * scale)
  const out: Box[] = []
  let free = { ...into }
  let i = 0
  while (i < areas.length) {
    const side = Math.max(0.001, Math.min(free.w, free.h))
    const row = [areas[i]!]
    let sum = areas[i]!
    let end = i + 1
    while (end < areas.length) {
      const next = areas[end]!
      if (worst([...row, next], sum + next, side) > worst(row, sum, side)) break
      row.push(next)
      sum += next
      end += 1
    }
    const depth = sum / side
    const wide = free.w >= free.h
    let along = wide ? free.y : free.x
    for (const a of row) {
      const len = a / depth
      out.push(wide ? { x: free.x, y: along, w: depth, h: len } : { x: along, y: free.y, w: len, h: depth })
      along += len
    }
    free = wide
      ? { x: free.x + depth, y: free.y, w: Math.max(0, free.w - depth), h: free.h }
      : { x: free.x, y: free.y + depth, w: free.w, h: Math.max(0, free.h - depth) }
    i = end
  }
  return out
}
