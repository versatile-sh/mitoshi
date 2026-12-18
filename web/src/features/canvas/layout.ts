export const NODE_W = 236
export const NODE_H = 96
export const COL_GAP = 96
export const ROW_GAP = 14
export const PAD = 40
export const FRAME_HEAD = 30
export const FRAME_PAD = 12
export const STACK = 8
const RADIUS = 10

export type LayoutNode = { id: string; group?: string }
export type LayoutEdge = { from: string; to: string }
export type LayoutInput = {
  nodes: LayoutNode[]
  edges: LayoutEdge[]
  expanded: ReadonlySet<string>
}

export type Placed = {
  id: string
  kind: 'node' | 'group'
  members: string[]
  group?: string
  depth: number
  x: number
  y: number
  w: number
  h: number
}

export type PlacedEdge = { id: string; from: string; to: string; d: string }
export type Frame = { id: string; group: string; x: number; y: number; w: number; h: number }
export type Layout = {
  items: Placed[]
  edges: PlacedEdge[]
  frames: Frame[]
  width: number
  height: number
}

export type Direction = 'left' | 'right' | 'up' | 'down'

export const groupId = (group: string): string => `group:${group}`

const visibleId = (n: LayoutNode, sizes: Map<string, number>, expanded: ReadonlySet<string>): string =>
  n.group && (sizes.get(n.group) ?? 0) > 1 && !expanded.has(n.group) ? groupId(n.group) : n.id

const link = (x1: number, y1: number, x2: number, y2: number): string => {
  if (Math.abs(y2 - y1) < 1) return `M${x1} ${y1}H${x2}`
  const mx = x2 - COL_GAP / 2
  const s = y2 > y1 ? 1 : -1
  const r = Math.min(RADIUS, Math.abs(y2 - y1) / 2)
  return `M${x1} ${y1}H${mx - r}Q${mx} ${y1} ${mx} ${y1 + s * r}V${y2 - s * r}Q${mx} ${y2} ${mx + r} ${y2}H${x2}`
}

const reachable = (adj: Map<string, string[]>, from: string, to: string, skipDirect: boolean): boolean => {
  const seen = new Set<string>([from])
  const stack = (adj.get(from) ?? []).filter((n) => !(skipDirect && n === to))
  while (stack.length) {
    const cur = stack.pop()
    if (cur === undefined || seen.has(cur)) continue
    if (cur === to) return true
    seen.add(cur)
    stack.push(...(adj.get(cur) ?? []))
  }
  return false
}

const reduce = (edges: LayoutEdge[]): LayoutEdge[] => {
  const adj = new Map<string, string[]>()
  for (const e of edges) adj.set(e.from, [...(adj.get(e.from) ?? []), e.to])
  return edges.filter((e) => !reachable(adj, e.from, e.to, true))
}

const depths = (ids: string[], edges: LayoutEdge[]): Map<string, number> => {
  const preds = new Map<string, string[]>()
  for (const e of edges) preds.set(e.to, [...(preds.get(e.to) ?? []), e.from])
  const memo = new Map<string, number>()
  const walking = new Set<string>()
  const depth = (id: string): number => {
    const known = memo.get(id)
    if (known !== undefined) return known
    if (walking.has(id)) return 0
    walking.add(id)
    const d = Math.max(-1, ...(preds.get(id) ?? []).map(depth)) + 1
    walking.delete(id)
    memo.set(id, d)
    return d
  }
  for (const id of ids) depth(id)
  return memo
}

export const buildLayout = ({ nodes, edges, expanded }: LayoutInput): Layout => {
  const sizes = new Map<string, number>()
  for (const n of nodes) if (n.group) sizes.set(n.group, (sizes.get(n.group) ?? 0) + 1)

  const items = new Map<string, Placed>()
  for (const n of nodes) {
    const id = visibleId(n, sizes, expanded)
    const existing = items.get(id)
    if (existing) {
      existing.members.push(n.id)
      continue
    }
    const grouped = id.startsWith('group:')
    items.set(id, {
      id,
      kind: grouped ? 'group' : 'node',
      members: [n.id],
      ...(n.group && (sizes.get(n.group) ?? 0) > 1 ? { group: n.group } : {}),
      depth: 0,
      x: 0,
      y: 0,
      w: NODE_W,
      h: NODE_H,
    })
  }

  const byNode = new Map(nodes.map((n) => [n.id, visibleId(n, sizes, expanded)]))
  const seen = new Set<string>()
  const visible: LayoutEdge[] = []
  for (const e of edges) {
    const from = byNode.get(e.from)
    const to = byNode.get(e.to)
    if (!from || !to || from === to) continue
    const key = `${from}>${to}`
    if (seen.has(key)) continue
    seen.add(key)
    visible.push({ from, to })
  }
  const kept = reduce(visible)

  const ids = [...items.keys()]
  const depthOf = depths(ids, kept)
  const columns: string[][] = []
  for (const id of ids) {
    const d = depthOf.get(id) ?? 0
    columns[d] = [...(columns[d] ?? []), id]
  }

  const order = new Map<string, number>()
  const preds = new Map<string, string[]>()
  for (const e of kept) preds.set(e.to, [...(preds.get(e.to) ?? []), e.from])
  const firstGroupIndex = new Map<string, number>()
  const sorted: string[][] = []
  columns.forEach((col, ci) => {
    const key = (id: string): number => {
      const p = (preds.get(id) ?? []).map((q) => order.get(q) ?? 0)
      return p.length ? p.reduce((a, b) => a + b, 0) / p.length : col.indexOf(id)
    }
    const groupKey = new Map<string, number[]>()
    for (const id of col) {
      const g = items.get(id)?.group
      if (g) groupKey.set(g, [...(groupKey.get(g) ?? []), key(id)])
    }
    col.forEach((id, i) => {
      const g = items.get(id)?.group
      if (g && !firstGroupIndex.has(`${ci}:${g}`)) firstGroupIndex.set(`${ci}:${g}`, i)
    })
    const rank = (id: string): number => {
      const g = items.get(id)?.group
      const ks = g ? groupKey.get(g) : undefined
      return ks && ks.length ? ks.reduce((a, b) => a + b, 0) / ks.length : key(id)
    }
    const next = col
      .map((id, i) => ({
        id,
        i,
        r: rank(id),
        g: firstGroupIndex.get(`${ci}:${items.get(id)?.group ?? ''}`) ?? i,
      }))
      .toSorted((a, b) => a.r - b.r || a.g - b.g || a.i - b.i)
      .map((o) => o.id)
    next.forEach((id, i) => order.set(id, i))
    sorted[ci] = next
  })

  const frames: Frame[] = []
  const heights = sorted.map((col) => {
    let y = 0
    let prev: string | undefined
    col.forEach((id, i) => {
      const g = items.get(id)?.kind === 'node' ? items.get(id)?.group : undefined
      if (g !== prev) y += prev ? FRAME_PAD : 0
      if (i > 0) y += ROW_GAP
      if (g !== prev && g) y += FRAME_HEAD
      y += NODE_H
      prev = g
    })
    return y + (prev ? FRAME_PAD : 0)
  })
  const total = Math.max(NODE_H, ...heights)

  sorted.forEach((col, ci) => {
    const x = PAD + ci * (NODE_W + COL_GAP)
    let y = PAD + (total - (heights[ci] ?? 0)) / 2
    let prev: string | undefined
    let start = 0
    const close = () => {
      if (prev)
        frames.push({
          id: `${groupId(prev)}@${ci}`,
          group: prev,
          x: x - FRAME_PAD,
          y: start,
          w: NODE_W + FRAME_PAD * 2,
          h: y - start + FRAME_PAD,
        })
    }
    col.forEach((id, i) => {
      const it = items.get(id)
      if (!it) return
      const g = it.kind === 'node' ? it.group : undefined
      if (g !== prev) {
        close()
        if (prev) y += FRAME_PAD
        if (i > 0) y += ROW_GAP
        if (g) {
          start = y
          y += FRAME_HEAD
        }
      } else if (i > 0) y += ROW_GAP
      it.depth = ci
      it.x = x
      it.y = y
      y += NODE_H
      prev = g
    })
    close()
  })

  const placed = [...items.values()]
  const get = (id: string): Placed | undefined => items.get(id)
  const placedEdges: PlacedEdge[] = []
  for (const e of kept) {
    const a = get(e.from)
    const b = get(e.to)
    if (!a || !b) continue
    placedEdges.push({
      id: `${e.from}>${e.to}`,
      from: e.from,
      to: e.to,
      d: link(
        Math.round(a.x + a.w + (a.kind === 'group' ? STACK : 0)),
        Math.round(a.y + a.h / 2),
        Math.round(b.x),
        Math.round(b.y + b.h / 2),
      ),
    })
  }

  const cols = Math.max(1, sorted.length)
  return {
    items: placed,
    edges: placedEdges,
    frames,
    width: PAD * 2 + cols * NODE_W + (cols - 1) * COL_GAP,
    height: PAD * 2 + total,
  }
}

export const neighbor = (items: Placed[], from: string, dir: Direction): string | null => {
  const cur = items.find((i) => i.id === from)
  if (!cur) return items[0]?.id ?? null
  const cy = cur.y + cur.h / 2
  let best: { id: string; score: number } | null = null
  for (const it of items) {
    if (it.id === cur.id) continue
    const dx = it.x - cur.x
    const dy = it.y + it.h / 2 - cy
    const horizontal = dir === 'left' || dir === 'right'
    const forward = dir === 'right' ? dx > 0 : dir === 'left' ? dx < 0 : dir === 'down' ? dy > 0 : dy < 0
    if (!forward) continue
    if (!horizontal && Math.abs(dx) > 1) continue
    const score = horizontal ? Math.abs(dx) * 4 + Math.abs(dy) : Math.abs(dy)
    if (!best || score < best.score) best = { id: it.id, score }
  }
  return best?.id ?? null
}
