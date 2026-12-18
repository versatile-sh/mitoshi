import type { Rect, SubDir } from './types'

export const NODE_W = 264
export const NODE_H = 112
export const STEP_W = 240
export const STEP_H = 104
export const FOLD_W = 176
export const FOLD_H = 56
export const PROFILE_W = 352
export const COL_GAP = 96
export const ROW_GAP = 14
export const SUB_GAP = 44
export const STEP_GAP = 32
export const SUB_PAD = 10
export const PROFILE_GAP = 20
export const PAD = 40
export const FRAME_HEAD = 30
export const FRAME_PAD = 12
export const STACK = 8
export const DOWN_GAP = 72
const RADIUS = 10

export type LayoutNode = { id: string; group?: string }
export type LayoutEdge = { from: string; to: string }
export type SubStepInput = { id: string; kind: 'step' | 'fold'; profileH: number | null }
export type SubFlowInput = { node: string; dir: SubDir; steps: SubStepInput[] }
export type LayoutInput = {
  nodes: LayoutNode[]
  edges: LayoutEdge[]
  expanded: ReadonlySet<string>
  sub?: SubFlowInput | null
  flow?: SubDir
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
  bounds: Rect
}

export type PlacedStep = Rect & { id: string; kind: 'step' | 'fold'; index: number; owner: string }
export type PlacedProfile = Rect & { id: string }
export type Region = Rect & { id: string }
export type PlacedEdge = { id: string; from: string; to: string; d: string; sub: boolean }
export type Frame = { id: string; group: string; x: number; y: number; w: number; h: number }
export type Layout = {
  items: Placed[]
  edges: PlacedEdge[]
  frames: Frame[]
  steps: PlacedStep[]
  profiles: PlacedProfile[]
  regions: Region[]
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

const linkDown = (x1: number, y1: number, x2: number, y2: number): string => {
  if (Math.abs(x2 - x1) < 1) return `M${x1} ${y1}V${y2}`
  const my = y2 - DOWN_GAP / 2
  const s = x2 > x1 ? 1 : -1
  const r = Math.min(RADIUS, Math.abs(x2 - x1) / 2)
  return `M${x1} ${y1}V${my - r}Q${x1} ${my} ${x1 + s * r} ${my}H${x2 - s * r}Q${x2} ${my} ${x2} ${my + r}V${y2}`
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

type Seg = { id: string; from: string; to: string; a: Point; b: Point }
type Point = { x: number; y: number }

type SubGeo = {
  w: number
  h: number
  card: { x: number; y: number }
  steps: (Rect & { id: string; kind: 'step' | 'fold'; index: number })[]
  profiles: PlacedProfile[]
  region: Rect
  out: { x: number; y: number }
  edges: Seg[]
}

const stepSize = (kind: 'step' | 'fold'): { w: number; h: number } =>
  kind === 'fold' ? { w: FOLD_W, h: FOLD_H } : { w: STEP_W, h: STEP_H }

const subGeometry = (sub: SubFlowInput): SubGeo => {
  const open = sub.steps.filter((s) => s.profileH !== null)
  const hang = open.length > 0
  const tallest = Math.max(0, ...open.map((s) => s.profileH ?? 0))
  const steps: SubGeo['steps'] = []
  const profiles: PlacedProfile[] = []
  const edges: SubGeo['edges'] = []
  const right = sub.dir === 'right'

  if (right) {
    const up = Math.max(NODE_H / 2, STEP_H / 2 + SUB_PAD)
    const down = Math.max(NODE_H / 2, STEP_H / 2 + SUB_PAD + (hang ? PROFILE_GAP + tallest : 0))
    const start = NODE_W + SUB_GAP
    let x = start
    sub.steps.forEach((s, index) => {
      const d = stepSize(s.kind)
      steps.push({ id: s.id, kind: s.kind, index, x, y: up - d.h / 2, w: d.w, h: d.h })
      let slot = d.w
      if (s.profileH !== null) {
        profiles.push({ id: s.id, x, y: up + d.h / 2 + PROFILE_GAP, w: PROFILE_W, h: s.profileH })
        slot = Math.max(slot, PROFILE_W)
        edges.push({
          id: `sub:${s.id}>profile`,
          from: s.id,
          to: `profile:${s.id}`,
          a: { x: x + d.w / 2, y: up + d.h / 2 },
          b: { x: x + d.w / 2, y: up + d.h / 2 + PROFILE_GAP },
        })
      }
      x += slot + STEP_GAP
    })
    const end = x - STEP_GAP
    let prev = { id: 'card', right: NODE_W }
    for (const st of steps) {
      edges.push({
        id: `sub:${prev.id}>${st.id}`,
        from: prev.id,
        to: st.id,
        a: { x: prev.right, y: up },
        b: { x: st.x, y: up },
      })
      prev = { id: st.id, right: st.x + st.w }
    }
    const last = steps[steps.length - 1]
    return {
      w: end + SUB_PAD,
      h: up + down,
      card: { x: 0, y: up - NODE_H / 2 },
      steps,
      profiles,
      region: {
        x: start - SUB_PAD,
        y: up - STEP_H / 2 - SUB_PAD,
        w: end - start + SUB_PAD * 2,
        h: STEP_H + SUB_PAD * 2 + (hang ? PROFILE_GAP + tallest : 0),
      },
      out: { x: last ? last.x + last.w : NODE_W, y: up },
      edges,
    }
  }

  const left = Math.max(NODE_W / 2, STEP_W / 2 + SUB_PAD)
  const rightSide = Math.max(NODE_W / 2, STEP_W / 2 + SUB_PAD + (hang ? PROFILE_GAP + PROFILE_W : 0))
  const start = NODE_H + SUB_GAP
  let y = start
  sub.steps.forEach((s, index) => {
    const d = stepSize(s.kind)
    steps.push({ id: s.id, kind: s.kind, index, x: left - d.w / 2, y, w: d.w, h: d.h })
    let slot = d.h
    if (s.profileH !== null) {
      const px = left + STEP_W / 2 + PROFILE_GAP
      profiles.push({ id: s.id, x: px, y, w: PROFILE_W, h: s.profileH })
      slot = Math.max(slot, s.profileH)
      edges.push({
        id: `sub:${s.id}>profile`,
        from: s.id,
        to: `profile:${s.id}`,
        a: { x: left + d.w / 2, y: y + d.h / 2 },
        b: { x: px, y: y + d.h / 2 },
      })
    }
    y += slot + STEP_GAP
  })
  const end = y - STEP_GAP
  let prev = { id: 'card', bottom: NODE_H }
  for (const st of steps) {
    edges.push({
      id: `sub:${prev.id}>${st.id}`,
      from: prev.id,
      to: st.id,
      a: { x: left, y: prev.bottom },
      b: { x: left, y: st.y },
    })
    prev = { id: st.id, bottom: st.y + st.h }
  }
  return {
    w: left + rightSide,
    h: end + SUB_PAD,
    card: { x: left - NODE_W / 2, y: 0 },
    steps,
    profiles,
    region: {
      x: left - STEP_W / 2 - SUB_PAD,
      y: start - SUB_PAD,
      w: STEP_W + SUB_PAD * 2 + (hang ? PROFILE_GAP + PROFILE_W : 0),
      h: end - start + SUB_PAD * 2,
    },
    out: { x: left + NODE_W / 2, y: NODE_H / 2 },
    edges,
  }
}

type Extent = (id: string) => { w: number; h: number }
type RowPlacement = { frames: Frame[]; width: number; height: number }

const placeRows = (
  sorted: string[][],
  items: Map<string, Placed>,
  extent: Extent,
  card: { owner: string; x: number; y: number } | null,
): RowPlacement => {
  const groupOf = (id: string): string | undefined =>
    items.get(id)?.kind === 'node' ? items.get(id)?.group : undefined
  const widths = sorted.map((row) => {
    let x = 0
    let prev: string | undefined
    row.forEach((id, i) => {
      const g = groupOf(id)
      if (g !== prev) x += prev ? FRAME_PAD : 0
      if (i > 0) x += ROW_GAP
      if (g !== prev && g) x += FRAME_PAD
      x += extent(id).w
      prev = g
    })
    return x + (prev ? FRAME_PAD : 0)
  })
  const total = Math.max(NODE_W, ...widths)
  const heads = sorted.map((row) => (row.some((id) => groupOf(id) !== undefined) ? FRAME_HEAD : 0))
  const frames: Frame[] = []
  let top = PAD
  sorted.forEach((row, ri) => {
    const head = heads[ri] ?? 0
    let x = PAD + (total - (widths[ri] ?? 0)) / 2
    let prev: string | undefined
    let start = 0
    let tall = 0
    let deep = 0
    const close = () => {
      if (prev)
        frames.push({
          id: `${groupId(prev)}@${ri}`,
          group: prev,
          x: start,
          y: top,
          w: x - start + FRAME_PAD,
          h: head + tall + FRAME_PAD,
        })
    }
    row.forEach((id, i) => {
      const it = items.get(id)
      if (!it) return
      const g = groupOf(id)
      if (g !== prev) {
        close()
        if (prev) x += FRAME_PAD
        if (i > 0) x += ROW_GAP
        if (g) {
          start = x
          x += FRAME_PAD
          tall = 0
        }
      } else if (i > 0) x += ROW_GAP
      const ext = extent(id)
      const own = card && id === card.owner ? card : { x: 0, y: 0 }
      it.depth = ri
      it.bounds = { x, y: top + head, w: ext.w, h: ext.h }
      it.x = x + own.x
      it.y = top + head + own.y
      x += ext.w
      tall = Math.max(tall, ext.h)
      deep = Math.max(deep, ext.h)
      prev = g
    })
    close()
    top += head + Math.max(NODE_H, deep) + (head > 0 ? FRAME_PAD : 0) + DOWN_GAP
  })
  return { frames, width: PAD * 2 + total, height: top - DOWN_GAP + PAD }
}

export const buildLayout = ({ nodes, edges, expanded, sub = null, flow = 'right' }: LayoutInput): Layout => {
  const down = flow === 'down'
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
      bounds: { x: 0, y: 0, w: NODE_W, h: NODE_H },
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

  const geo = sub && items.get(sub.node)?.kind === 'node' ? subGeometry(sub) : null
  const extent: Extent = (id) => (geo && id === sub?.node ? { w: geo.w, h: geo.h } : { w: NODE_W, h: NODE_H })

  const colW = sorted.map((col) => Math.max(NODE_W, ...col.map((id) => extent(id).w)))
  const colX = colW.map((_, ci) => PAD + colW.slice(0, ci).reduce((n, w) => n + w + COL_GAP, 0))

  const frames: Frame[] = []
  const heights = sorted.map((col) => {
    let y = 0
    let prev: string | undefined
    col.forEach((id, i) => {
      const g = items.get(id)?.kind === 'node' ? items.get(id)?.group : undefined
      if (g !== prev) y += prev ? FRAME_PAD : 0
      if (i > 0) y += ROW_GAP
      if (g !== prev && g) y += FRAME_HEAD
      y += extent(id).h
      prev = g
    })
    return y + (prev ? FRAME_PAD : 0)
  })
  const total = Math.max(NODE_H, ...heights)

  const placedSteps: PlacedStep[] = []
  const placedProfiles: PlacedProfile[] = []
  const regions: Region[] = []
  const subEdges: PlacedEdge[] = []

  const rowsPlaced = down
    ? placeRows(sorted, items, extent, geo && sub ? { owner: sub.node, ...geo.card } : null)
    : null
  if (rowsPlaced) frames.push(...rowsPlaced.frames)

  const columnPass = rowsPlaced ? [] : sorted
  columnPass.forEach((col, ci) => {
    const x = colX[ci] ?? PAD
    const cw = colW[ci] ?? NODE_W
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
          w: cw + FRAME_PAD * 2,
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
      const ext = extent(id)
      it.depth = ci
      it.bounds = { x, y, w: ext.w, h: ext.h }
      const own = geo && id === sub?.node ? geo.card : { x: 0, y: 0 }
      it.x = x + own.x
      it.y = y + own.y
      y += ext.h
      prev = g
    })
    close()
  })

  if (sub && geo) {
    const owner = items.get(sub.node)
    if (owner) {
      const o = owner.bounds
      for (const st of geo.steps) placedSteps.push({ ...st, owner: sub.node, x: o.x + st.x, y: o.y + st.y })
      for (const pr of geo.profiles) placedProfiles.push({ ...pr, x: o.x + pr.x, y: o.y + pr.y })
      regions.push({
        id: `region:${sub.node}`,
        x: o.x + geo.region.x,
        y: o.y + geo.region.y,
        w: geo.region.w,
        h: geo.region.h,
      })
      const origin = (id: string) => (id === 'card' ? sub.node : id)
      for (const e of geo.edges) {
        const a = { x: Math.round(o.x + e.a.x), y: Math.round(o.y + e.a.y) }
        const b = { x: Math.round(o.x + e.b.x), y: Math.round(o.y + e.b.y) }
        subEdges.push({
          id: e.id.replace(/^sub:card/, `sub:${sub.node}`),
          from: origin(e.from),
          to: e.to,
          d: a.y === b.y ? `M${a.x} ${a.y}H${b.x}` : `M${a.x} ${a.y}V${b.y}`,
          sub: true,
        })
      }
    }
  }

  const placed = [...items.values()]
  const get = (id: string): Placed | undefined => items.get(id)
  const placedEdges: PlacedEdge[] = []
  for (const e of kept) {
    const a = get(e.from)
    const b = get(e.to)
    if (!a || !b) continue
    const stack = a.kind === 'group' ? STACK : 0
    const owner = geo && a.id === sub?.node
    const port = down
      ? { x: a.x + a.w / 2, y: owner ? a.bounds.y + a.bounds.h : a.y + a.h + stack }
      : owner
        ? { x: a.bounds.x + geo.out.x, y: a.bounds.y + geo.out.y }
        : { x: a.x + a.w + stack, y: a.y + a.h / 2 }
    const d = down
      ? linkDown(Math.round(port.x), Math.round(port.y), Math.round(b.x + b.w / 2), Math.round(b.y))
      : link(Math.round(port.x), Math.round(port.y), Math.round(b.x), Math.round(b.y + b.h / 2))
    placedEdges.push({ id: `${e.from}>${e.to}`, from: e.from, to: e.to, d, sub: false })
  }

  const cols = Math.max(1, sorted.length)
  return {
    items: placed,
    edges: [...placedEdges, ...subEdges],
    frames,
    steps: placedSteps,
    profiles: placedProfiles,
    regions,
    width: rowsPlaced
      ? rowsPlaced.width
      : PAD * 2 + (colW.reduce((n, w) => n + w, 0) || NODE_W) + (cols - 1) * COL_GAP,
    height: rowsPlaced ? rowsPlaced.height : PAD * 2 + total,
  }
}

export type Box = Rect & { id: string }

const across = (items: Box[], from: string, dir: Direction): string | null => {
  const cur = items.find((i) => i.id === from)
  if (!cur) return items[0]?.id ?? null
  const cy = cur.y + cur.h / 2
  const cx = cur.x + cur.w / 2
  let best: { id: string; score: number } | null = null
  for (const it of items) {
    if (it.id === cur.id) continue
    const dx = it.x - cur.x
    const dy = it.y + it.h / 2 - cy
    const horizontal = dir === 'left' || dir === 'right'
    const forward = dir === 'right' ? dx > 0 : dir === 'left' ? dx < 0 : dir === 'down' ? dy > 0 : dy < 0
    if (!forward) continue
    if (!horizontal && Math.abs(it.x + it.w / 2 - cx) > 1) continue
    const score = horizontal ? Math.abs(dx) * 4 + Math.abs(dy) : Math.abs(dy)
    if (!best || score < best.score) best = { id: it.id, score }
  }
  return best?.id ?? null
}

const transposed: Record<Direction, Direction> = { left: 'up', right: 'down', up: 'left', down: 'right' }

const swapAxes = (b: Box): Box => ({ id: b.id, x: b.y, y: b.x, w: b.h, h: b.w })

export const neighbor = (items: Box[], from: string, dir: Direction, flow: SubDir = 'right'): string | null =>
  flow === 'down' ? across(items.map(swapAxes), from, transposed[dir]) : across(items, from, dir)
