import { describe, expect, it } from 'vite-plus/test'
import {
  buildLayout,
  COL_GAP,
  neighbor,
  NODE_H,
  NODE_W,
  PAD,
  PROFILE_GAP,
  PROFILE_W,
  STEP_GAP,
  STEP_H,
  STEP_W,
  SUB_GAP,
  type Layout,
  type SubFlowInput,
} from './layout'
import type { Rect } from './types'

const nodes = [{ id: 'a' }, { id: 'b' }, { id: 'c' }]
const edges = [
  { from: 'a', to: 'b' },
  { from: 'b', to: 'c' },
]

const steps = (n: number, profileAt = -1, profileH = 200): SubFlowInput['steps'] =>
  Array.from({ length: n }, (_, i) => ({
    id: `s${i}`,
    kind: 'step' as const,
    profileH: i === profileAt ? profileH : null,
  }))

const layoutOf = (sub: SubFlowInput | null): Layout => buildLayout({ nodes, edges, expanded: new Set(), sub })

const rects = (l: Layout): (Rect & { id: string })[] => [
  ...l.items.map((i) => ({ id: i.id, x: i.x, y: i.y, w: i.w, h: i.h })),
  ...l.steps,
  ...l.profiles.map((p) => ({ ...p, id: `profile:${p.id}` })),
]

const overlaps = (a: Rect, b: Rect): boolean =>
  a.x < b.x + b.w && b.x < a.x + a.w && a.y < b.y + b.h && b.y < a.y + a.h

const item = (l: Layout, id: string) => {
  const found = l.items.find((i) => i.id === id)
  if (!found) throw new Error(`missing item ${id}`)
  return found
}

describe('buildLayout without a sub-flow', () => {
  it('places columns one card wide apart', () => {
    const l = layoutOf(null)
    expect(item(l, 'a').x).toBe(PAD)
    expect(item(l, 'b').x).toBe(PAD + NODE_W + COL_GAP)
    expect(l.steps).toHaveLength(0)
    expect(l.profiles).toHaveLength(0)
    expect(l.regions).toHaveLength(0)
  })

  it('keeps the bounds of a plain item equal to its card', () => {
    const a = item(layoutOf(null), 'a')
    expect(a.bounds).toEqual({ x: a.x, y: a.y, w: NODE_W, h: NODE_H })
  })
})

describe('buildLayout with steps to the right', () => {
  const sub: SubFlowInput = { node: 'b', dir: 'right', steps: steps(3) }

  it('chains the steps after the job card on the same row', () => {
    const l = layoutOf(sub)
    const b = item(l, 'b')
    expect(l.steps).toHaveLength(3)
    const [first, second, third] = l.steps
    expect(first?.x).toBe(b.x + NODE_W + SUB_GAP)
    expect(second?.x).toBe((first?.x ?? 0) + STEP_W + STEP_GAP)
    expect(third?.x).toBe((second?.x ?? 0) + STEP_W + STEP_GAP)
    for (const st of l.steps) expect(st.y + STEP_H / 2).toBe(b.y + NODE_H / 2)
  })

  it('pushes the next column past the whole chain', () => {
    const l = layoutOf(sub)
    const b = item(l, 'b')
    const c = item(l, 'c')
    const last = l.steps[2]
    expect(c.x).toBeGreaterThanOrEqual((last?.x ?? 0) + STEP_W + COL_GAP)
    expect(b.bounds.w).toBeGreaterThan(NODE_W + SUB_GAP + 3 * STEP_W)
  })

  it('leaves no two blocks overlapping', () => {
    const all = rects(layoutOf({ node: 'b', dir: 'right', steps: steps(4, 1) }))
    for (const [i, a] of all.entries())
      for (const b of all.slice(i + 1)) expect(overlaps(a, b), `${a.id} vs ${b.id}`).toBe(false)
  })

  it('draws one sub edge per link and keeps the job to job edge', () => {
    const l = layoutOf(sub)
    expect(l.edges.filter((e) => e.sub)).toHaveLength(3)
    expect(l.edges.filter((e) => !e.sub)).toHaveLength(2)
  })

  it('leaves the job to job edge from the end of the chain', () => {
    const l = layoutOf(sub)
    const out = l.edges.find((e) => e.id === 'b>c')
    const last = l.steps[2]
    expect(out?.d.startsWith(`M${(last?.x ?? 0) + STEP_W} `)).toBe(true)
  })

  it('hangs an open profile under its step', () => {
    const l = layoutOf({ node: 'b', dir: 'right', steps: steps(3, 1, 180) })
    const profile = l.profiles[0]
    const step = l.steps[1]
    expect(profile?.id).toBe('s1')
    expect(profile?.x).toBe(step?.x)
    expect(profile?.y).toBe((step?.y ?? 0) + STEP_H + PROFILE_GAP)
    expect(profile?.w).toBe(PROFILE_W)
    expect(item(l, 'b').bounds.h).toBeGreaterThan(180 + STEP_H)
  })

  it('widens the slot of an open step so the next step clears the profile', () => {
    const l = layoutOf({ node: 'b', dir: 'right', steps: steps(3, 0) })
    const [first, second] = l.steps
    expect((second?.x ?? 0) - (first?.x ?? 0)).toBe(PROFILE_W + STEP_GAP)
  })
})

describe('buildLayout with steps downward', () => {
  const sub: SubFlowInput = { node: 'b', dir: 'down', steps: steps(3) }

  it('stacks the steps under the job card, centred on it', () => {
    const l = layoutOf(sub)
    const b = item(l, 'b')
    const [first, second] = l.steps
    expect(first?.y).toBe(b.y + NODE_H + SUB_GAP)
    expect(second?.y).toBe((first?.y ?? 0) + STEP_H + STEP_GAP)
    for (const st of l.steps) expect(st.x + st.w / 2).toBe(b.x + NODE_W / 2)
  })

  it('keeps the column as narrow as the card and as tall as the chain', () => {
    const b = item(layoutOf(sub), 'b')
    expect(b.bounds.w).toBe(NODE_W)
    expect(b.bounds.h).toBeGreaterThan(NODE_H + SUB_GAP + 3 * STEP_H)
  })

  it('places an open profile to the right of its step', () => {
    const l = layoutOf({ node: 'b', dir: 'down', steps: steps(3, 2, 160) })
    const profile = l.profiles[0]
    const step = l.steps[2]
    expect(profile?.y).toBe(step?.y)
    expect(profile?.x).toBe((step?.x ?? 0) + STEP_W + PROFILE_GAP)
  })

  it('leaves no two blocks overlapping', () => {
    const all = rects(layoutOf({ node: 'a', dir: 'down', steps: steps(5, 3) }))
    for (const [i, a] of all.entries())
      for (const b of all.slice(i + 1)) expect(overlaps(a, b), `${a.id} vs ${b.id}`).toBe(false)
  })
})

describe('buildLayout ignores a sub-flow it cannot show', () => {
  it('skips an unknown node', () => {
    const l = layoutOf({ node: 'zzz', dir: 'right', steps: steps(2) })
    expect(l.steps).toHaveLength(0)
  })

  it('skips a node folded inside a collapsed matrix', () => {
    const l = buildLayout({
      nodes: [
        { id: 'm0', group: 'm' },
        { id: 'm1', group: 'm' },
      ],
      edges: [],
      expanded: new Set(),
      sub: { node: 'm0', dir: 'right', steps: steps(2) },
    })
    expect(l.steps).toHaveLength(0)
  })
})

describe('neighbor across the chain', () => {
  it('moves from the card to the first step going right', () => {
    const l = layoutOf({ node: 'b', dir: 'right', steps: steps(3) })
    const boxes = [...l.items, ...l.steps]
    expect(neighbor(boxes, 'b', 'right')).toBe('s0')
    expect(neighbor(boxes, 's0', 'left')).toBe('b')
    expect(neighbor(boxes, 's2', 'right')).toBe('c')
  })

  it('moves down the chain when it hangs downward', () => {
    const l = layoutOf({ node: 'b', dir: 'down', steps: steps(3) })
    const boxes = [...l.items, ...l.steps]
    expect(neighbor(boxes, 'b', 'down')).toBe('s0')
    expect(neighbor(boxes, 's0', 'down')).toBe('s1')
    expect(neighbor(boxes, 's1', 'up')).toBe('s0')
  })
})
