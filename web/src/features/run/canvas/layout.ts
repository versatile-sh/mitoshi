import { clamp } from '../../../lib/stats'
import type { GraphEdge } from './graph'

export type Size = { id: string; width: number; height: number }

export type Placed = Size & { x: number; y: number }

/** One drawn piece of link: from a box, or from a pass between boxes, to the next one on the way; or the straight way through a stage, once for all the links that pass there. */
export type Wire = { id: string; path: string; from: ReadonlySet<string>; to: string }

export type Layout = { boxes: ReadonlyMap<string, Placed>; wires: Wire[]; width: number; height: number }

/** The room between two stages, between two boxes of a stage, and between the parts of a stage that wrapped. */
export type Gaps = { across: number; down: number; beside: number }

/** Which way a run is read: from left to right, from top to bottom, or from top to bottom with few boxes side by side, for a narrow screen. */
export type Flow = 'across' | 'down' | 'narrow'

type Item = Size & { real: boolean; target: string }

type Hop = { from: string; to: string; sources: Set<string>; target: string }

type Near = ReadonlyMap<string, readonly string[]>

const PASS = 6

const SWEEPS = 6

const LOOSE = 1e-4

const SPLIT_BELOW = 0.85

const WORTH = 1.12

const SHEETS: Record<Flow, { width: number; height: number }> = {
  across: { width: 1600, height: 720 },
  down: { width: 640, height: 1200 },
  narrow: { width: 640, height: 640 },
}

const EMPTY: readonly string[] = []

const round = (v: number): number => Math.round(v * 10) / 10

const group = (pairs: readonly (readonly [string, string])[]): Near => {
  const m = new Map<string, string[]>()
  for (const [key, value] of pairs) {
    const at = m.get(key)
    if (at) at.push(value)
    else m.set(key, [value])
  }
  return m
}

const depths = (ids: readonly string[], links: readonly GraphEdge[]): Map<string, number> => {
  const before = group(links.map((l) => [l.to, l.from]))
  const known = new Map<string, number>()
  const open = new Set<string>()
  const depth = (id: string): number => {
    const at = known.get(id)
    if (at !== undefined) return at
    if (open.has(id)) return 0
    open.add(id)
    const v = (before.get(id) ?? EMPTY).reduce((most, from) => Math.max(most, depth(from) + 1), 0)
    open.delete(id)
    known.set(id, v)
    return v
  }
  for (const id of ids) depth(id)
  return known
}

const stack = (column: readonly Size[], down: number): number =>
  column.reduce((h, b) => h + b.height + down, -down)

const widest = (column: readonly Size[]): number => column.reduce((w, b) => Math.max(w, b.width), 0)

const wrapped = (column: readonly Size[], tall: number, down: number): Size[][] => {
  const total = stack(column, down)
  const parts = Math.max(1, Math.ceil((total + down) / (tall + down)))
  if (parts === 1) return [[...column]]
  const each = total / parts
  const out: Size[][] = [[]]
  let filled = 0
  for (const b of column) {
    const last = out.at(-1) ?? []
    if (last.length > 0 && filled + b.height / 2 > each && out.length < parts) {
      out.push([b])
      filled = b.height + down
    } else {
      last.push(b)
      filled += b.height + down
    }
  }
  return out
}

const zoomOf = (stages: readonly (readonly Size[][])[], gaps: Gaps, flow: Flow): number => {
  const sheet = SHEETS[flow]
  const width = stages.reduce(
    (w, stage) => w + stage.reduce((s, c) => s + widest(c) + gaps.beside, -gaps.beside) + gaps.across,
    -gaps.across,
  )
  const height = Math.max(...stages.flatMap((stage) => stage.map((c) => stack(c, gaps.down))))
  return Math.min(1, sheet.width / width, sheet.height / height)
}

const inSheet = (stages: readonly (readonly Size[])[], gaps: Gaps, flow: Flow): Size[][][] => {
  const whole = stages.map((s) => [[...s]])
  const start = zoomOf(whole, gaps, flow)
  if (start >= SPLIT_BELOW) return whole
  const least = Math.max(...stages.flat().map((b) => b.height))
  const most = Math.max(...stages.map((s) => stack(s, gaps.down)))
  let best = { stages: whole, zoom: start * WORTH }
  for (let tall = most; tall >= least; tall *= 0.88) {
    const tried = stages.map((s) => wrapped(s, tall, gaps.down))
    const zoom = zoomOf(tried, gaps, flow)
    if (zoom > best.zoom + 0.001) best = { stages: tried, zoom }
  }
  return best.stages
}

type Room = { down: number; whole: number }

const wantedBy = (id: string, near: Near, middle: ReadonlyMap<string, number>): number => {
  const around = near.get(id) ?? EMPTY
  if (around.length === 0) return middle.get(id) ?? 0
  let sum = 0
  for (const other of around) sum += middle.get(other) ?? 0
  return sum / around.length
}

const settle = (column: Item[], near: Near, middle: Map<string, number>, { down, whole }: Room): void => {
  const want = new Map(column.map((b) => [b.id, wantedBy(b.id, near, middle)] as const))
  column.sort((a, b) => (want.get(a.id) ?? 0) - (want.get(b.id) ?? 0))
  const offsets: number[] = []
  const blocks: { sum: number; n: number; weight: number }[] = []
  let offset = 0
  column.forEach((b, i) => {
    const above = column[i - 1]
    if (above) offset += above.height / 2 + down + b.height / 2
    offsets.push(offset)
    const weight = near.has(b.id) ? 1 : LOOSE
    const block = { sum: ((want.get(b.id) ?? 0) - offset) * weight, n: 1, weight }
    for (
      let last = blocks.at(-1);
      last && last.sum / last.weight > block.sum / block.weight;
      last = blocks.at(-1)
    ) {
      block.sum += last.sum
      block.weight += last.weight
      block.n += last.n
      blocks.pop()
    }
    blocks.push(block)
  })
  const least = (column[0]?.height ?? 0) / 2
  const most = whole - (column.at(-1)?.height ?? 0) / 2 - offset
  let i = 0
  for (const { sum, n, weight } of blocks) {
    const top = clamp(sum / weight, least, most)
    for (const end = i + n; i < end; i++) middle.set(column[i]?.id ?? '', top + (offsets[i] ?? 0))
  }
}

const routed = (
  columns: Item[][],
  columnOf: ReadonlyMap<string, number>,
  links: readonly GraphEdge[],
): Hop[] => {
  const hops = new Map<string, Hop>()
  const hop = (from: string, to: string, l: GraphEdge): void => {
    const key = `${from}>${to}`
    const at = hops.get(key)
    if (at) at.sources.add(l.from)
    else hops.set(key, { from, to, sources: new Set([l.from]), target: l.to })
  }
  const passes = new Set<string>()
  for (const l of links) {
    const start = columnOf.get(l.from) ?? 0
    const end = columnOf.get(l.to) ?? 0
    let at = l.from
    for (let c = start + 1; c < end; c++) {
      const id = `~${l.to}@${c}`
      if (!passes.has(id)) {
        passes.add(id)
        columns[c]?.push({ id, width: 0, height: PASS, real: false, target: l.to })
      }
      hop(at, id, l)
      at = id
    }
    hop(at, l.to, l)
  }
  return [...hops.values()]
}

const turned = <T extends Size>(b: T): T => ({ ...b, width: b.height, height: b.width })

type Pen = { at: (along: number, side: number) => string; straight: (to: number) => string }

const PENS: Record<'across' | 'down', Pen> = {
  across: { at: (along, side) => `${along} ${side}`, straight: (to) => `H${to}` },
  down: { at: (along, side) => `${side} ${along}`, straight: (to) => `V${to}` },
}

/** Places boxes in stages by how long the way to them is, wraps a stage too big for a screen, and draws one curve per link. */
export const layoutOf = (
  boxesIn: readonly Size[],
  links: readonly GraphEdge[],
  gaps: Gaps,
  flow: Flow = 'across',
): Layout => {
  if (boxesIn.length === 0) return { boxes: new Map(), wires: [], width: 0, height: 0 }
  const down = flow !== 'across'
  const sizes = down ? boxesIn.map(turned) : boxesIn
  const pen = PENS[down ? 'down' : 'across']
  const ids = new Set(sizes.map((s) => s.id))
  const known = links.filter((l) => l.from !== l.to && ids.has(l.from) && ids.has(l.to))
  const depth = depths([...ids], known)
  const stages: Size[][] = []
  for (const s of sizes) (stages[depth.get(s.id) ?? 0] ??= []).push(s)
  const parts = inSheet(
    Array.from(stages, (s) => s ?? []).filter((s) => s.length > 0),
    gaps,
    flow,
  )
  const columns: Item[][] = parts.flat().map((c) => c.map((s) => ({ ...s, real: true, target: '' })))
  const columnOf = new Map(columns.flatMap((c, i) => c.map((b) => [b.id, i] as const)))
  const forward = known.filter((l) => (columnOf.get(l.from) ?? 0) < (columnOf.get(l.to) ?? 0))
  const hops = routed(columns, columnOf, forward)

  const middle = new Map<string, number>()
  for (const c of columns) {
    let y = 0
    for (const b of c) {
      middle.set(b.id, y + b.height / 2)
      y += b.height + gaps.down
    }
  }
  const room: Room = { down: gaps.down, whole: Math.max(...columns.map((c) => stack(c, gaps.down))) }
  const before = group(hops.map((h) => [h.to, h.from]))
  const after = group(hops.map((h) => [h.from, h.to]))
  for (let i = 0; i < SWEEPS; i++) {
    columns.forEach((c, k) => {
      if (k > 0) settle(c, before, middle, room)
    })
    columns.toReversed().forEach((c, k) => {
      if (k > 0) settle(c, after, middle, room)
    })
  }

  const lefts: number[] = []
  const rights: number[] = []
  let x = 0
  for (const stage of parts)
    stage.forEach((c, i) => {
      lefts.push(x)
      rights.push(x + widest(c))
      x += widest(c) + (i === stage.length - 1 ? gaps.across : gaps.beside)
    })
  const all = columns.flat()
  const top = Math.min(...all.map((b) => (middle.get(b.id) ?? 0) - b.height / 2))
  const bottom = Math.max(...all.map((b) => (middle.get(b.id) ?? 0) + b.height / 2))
  const placeOf = new Map(columns.flatMap((c, i) => c.map((b) => [b.id, { item: b, column: i }] as const)))
  const yOf = (id: string): number => round((middle.get(id) ?? 0) - top)

  const boxes = new Map<string, Placed>()
  columns.forEach((c, i) => {
    for (const b of c)
      if (b.real) {
        const along = lefts[i] ?? 0
        const side = round(yOf(b.id) - b.height / 2)
        const { id, width, height } = down ? turned(b) : b
        boxes.set(id, { id, width, height, x: down ? side : along, y: down ? along : side })
      }
  })
  const wires = hops.map((h): Wire => {
    const a = placeOf.get(h.from)
    const b = placeOf.get(h.to)
    const start = a?.item.real ? (lefts[a.column] ?? 0) + a.item.width : (rights[a?.column ?? 0] ?? 0)
    const edge = rights[a?.column ?? 0] ?? 0
    const end = lefts[b?.column ?? 0] ?? 0
    const bend = round((edge + end) / 2)
    const [y1, y2] = [yOf(h.from), yOf(h.to)]
    const lead = edge > start ? pen.straight(edge) : ''
    return {
      id: `${h.from}>${h.to}`,
      path: `M${pen.at(start, y1)}${lead}C${pen.at(bend, y1)} ${pen.at(bend, y2)} ${pen.at(end, y2)}`,
      from: h.sources,
      to: h.target,
    }
  })
  const passes = new Map<string, Wire>()
  for (const { to: id, sources, target } of hops) {
    const pass = placeOf.get(id)
    if (!pass || pass.item.real) continue
    const path = `M${pen.at(lefts[pass.column] ?? 0, yOf(id))}${pen.straight(rights[pass.column] ?? 0)}`
    passes.set(id, { id, path, from: new Set([...(passes.get(id)?.from ?? []), ...sources]), to: target })
  }
  const along = rights.at(-1) ?? 0
  const side = round(bottom - top)
  return {
    boxes,
    wires: [...wires, ...passes.values()],
    width: down ? side : along,
    height: down ? along : side,
  }
}

/** The same boxes in every way a run can be read, each laid out when it is asked for. */
export const waysOf = (
  sizesIn: (flow: Flow) => readonly Size[],
  links: readonly GraphEdge[],
  gaps: Readonly<Record<Flow, Gaps>>,
): ((flow: Flow) => Layout) => {
  const known = new Map<Flow, Layout>()
  return (flow) => {
    const layout = known.get(flow) ?? layoutOf(sizesIn(flow), links, gaps[flow], flow)
    known.set(flow, layout)
    return layout
  }
}
