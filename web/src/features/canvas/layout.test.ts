import { describe, expect, it } from 'vite-plus/test'
import {
  buildLayout,
  COL_GAP,
  DOWN_GAP,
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

const diamond = [{ id: 'a' }, { id: 'b' }, { id: 'c' }, { id: 'd' }]
const diamondEdges = [
  { from: 'a', to: 'b' },
  { from: 'a', to: 'c' },
  { from: 'b', to: 'd' },
  { from: 'c', to: 'd' },
]

const centre = (i: { x: number; w: number }): number => i.x + i.w / 2

const downOf = (extra: Partial<Parameters<typeof buildLayout>[0]> = {}): Layout =>
  buildLayout({ nodes: diamond, edges: diamondEdges, expanded: new Set(), flow: 'down', ...extra })

describe('buildLayout flowing top to bottom', () => {
  it('stacks the depth levels downward, one card and a gap apart', () => {
    const l = downOf()
    expect(item(l, 'a').y).toBe(PAD)
    expect(item(l, 'b').y).toBe(PAD + NODE_H + DOWN_GAP)
    expect(item(l, 'c').y).toBe(item(l, 'b').y)
    expect(item(l, 'd').y).toBe(PAD + 2 * (NODE_H + DOWN_GAP))
  })

  it('spreads the siblings of one level along the row and centres the parent over them', () => {
    const l = downOf()
    const b = item(l, 'b')
    const c = item(l, 'c')
    expect(b.x).not.toBe(c.x)
    expect(b.y).toBe(c.y)
    expect(centre(item(l, 'a'))).toBeCloseTo((centre(b) + centre(c)) / 2, 0)
  })

  it('leaves no two cards overlapping', () => {
    const boxes = downOf().items
    for (const a of boxes) for (const b of boxes) if (a.id < b.id) expect(overlaps(a, b)).toBe(false)
  })

  it('sizes the canvas to hold every card and its padding', () => {
    const l = downOf()
    const right = Math.max(...l.items.map((i) => i.x + i.w))
    const bottom = Math.max(...l.items.map((i) => i.y + i.h))
    expect(l.width).toBe(right + PAD)
    expect(l.height).toBe(bottom + PAD)
  })

  it('leaves the bottom of the parent and enters the top of the child', () => {
    const l = downOf()
    const a = item(l, 'a')
    const edge = l.edges.find((e) => e.id === 'a>b')
    expect(edge?.d.startsWith(`M${a.x + a.w / 2} ${a.y + a.h}V`)).toBe(true)
    const b = item(l, 'b')
    expect(edge?.d.endsWith(`V${b.y}`)).toBe(true)
  })

  it('keeps one edge per dependency', () => {
    expect(downOf().edges.map((e) => e.id)).toEqual(['a>b', 'a>c', 'b>d', 'c>d'])
  })

  it('leaves the left to right placement untouched when the flow is right', () => {
    const right = buildLayout({ nodes: diamond, edges: diamondEdges, expanded: new Set() })
    expect(item(right, 'a').x).toBe(PAD)
    expect(item(right, 'b').x).toBe(PAD + NODE_W + COL_GAP)
    expect(item(right, 'b').y).not.toBe(item(right, 'c').y)
  })

  it('frames an expanded matrix and keeps its cards inside', () => {
    const l = buildLayout({
      nodes: [{ id: 'a' }, { id: 'm1', group: 'm' }, { id: 'm2', group: 'm' }, { id: 'z' }],
      edges: [
        { from: 'a', to: 'm1' },
        { from: 'a', to: 'm2' },
        { from: 'm1', to: 'z' },
        { from: 'm2', to: 'z' },
      ],
      expanded: new Set(['m']),
      flow: 'down',
    })
    const frame = l.frames[0]
    expect(frame).toBeDefined()
    for (const id of ['m1', 'm2']) {
      const i = item(l, id)
      expect(i.x).toBeGreaterThanOrEqual(frame?.x ?? Infinity)
      expect(i.x + i.w).toBeLessThanOrEqual((frame?.x ?? 0) + (frame?.w ?? 0))
      expect(i.y).toBeGreaterThan(frame?.y ?? Infinity)
      expect(i.y + i.h).toBeLessThanOrEqual((frame?.y ?? 0) + (frame?.h ?? 0))
    }
  })

  it('hangs the steps of an open job under it with no overlap', () => {
    const l = downOf({ sub: { node: 'b', dir: 'down', steps: steps(2, 0) } })
    const boxes = rects(l)
    for (const a of boxes) for (const b of boxes) if (a.id < b.id) expect(overlaps(a, b)).toBe(false)
  })
})

describe('neighbor when the flow runs top to bottom', () => {
  it('goes down to a dependant and up to its dependency', () => {
    const l = downOf()
    expect(neighbor(l.items, 'a', 'down', 'down')).toMatch(/^[bc]$/)
    expect(neighbor(l.items, 'b', 'up', 'down')).toBe('a')
    expect(neighbor(l.items, 'b', 'down', 'down')).toBe('d')
  })

  it('moves between siblings with the horizontal arrows', () => {
    const l = downOf()
    const left = item(l, 'b').x < item(l, 'c').x ? 'b' : 'c'
    const right = left === 'b' ? 'c' : 'b'
    expect(neighbor(l.items, left, 'right', 'down')).toBe(right)
    expect(neighbor(l.items, right, 'left', 'down')).toBe(left)
  })
})
