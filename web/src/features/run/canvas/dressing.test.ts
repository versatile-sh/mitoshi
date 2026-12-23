import { afterEach, beforeEach, describe, expect, it, vi } from 'vite-plus/test'
import { BATCH, createDressing, type Part } from './dressing'

const room = { width: 1000, height: 600 }

const far = { x: 0, y: 0, z: 0.3 }

const near = { x: 0, y: 0, z: 1 }

const part = (x: number, y: number): Part & { said: string[] } => {
  const said: string[] = []
  return {
    x,
    y,
    width: 100,
    height: 20,
    said,
    says: 'detail',
    el: { dataset: {}, style: { setProperty: (_, value) => said.push(value) } },
  }
}

const many = (count: number) => Array.from({ length: count }, (_, i) => part(0, i))

const detailsOf = (parts: readonly Part[]) => parts.map((p) => p.el.dataset['detail'])

let frames: (() => void)[] = []

const nextFrame = () => {
  const now = frames
  frames = []
  for (const run of now) run()
}

beforeEach(() => {
  frames = []
  vi.stubGlobal('requestAnimationFrame', (run: () => void) => frames.push(run))
  vi.stubGlobal('cancelAnimationFrame', () => {
    frames = []
  })
})

afterEach(() => {
  vi.unstubAllGlobals()
})

const drawnNear = (parts: readonly Part[]) => {
  const dressing = createDressing()
  dressing.know(parts)
  dressing.dress({ view: near, room, rests: true })
  return dressing
}

const count = (parts: readonly Part[], detail: string) => detailsOf(parts).filter((d) => d === detail).length

describe('the text and the details of the canvas', () => {
  it('are there at the first draw, in sight or not, however much there is', () => {
    const parts = [...many(BATCH * 3), part(5000, 0)]
    drawnNear(parts)
    expect(count(parts, 'all')).toBe(BATCH * 3 + 1)
    expect(frames).toHaveLength(0)
  })

  it('are there at once too for what is drawn later', () => {
    const [first, second] = [many(BATCH * 2), many(BATCH * 2)]
    const { know, dress } = drawnNear(first)
    know([...first, ...second])
    dress({ view: near, room, rests: true })
    expect(count(second, 'all')).toBe(BATCH * 2)
  })

  it('follow the hand while little is in sight', () => {
    const parts = many(BATCH)
    drawnNear(parts).dress({ view: far, room, rests: false })
    expect(count(parts, 'names')).toBe(BATCH)
    expect(frames).toHaveLength(0)
  })

  it('wait for the hand to rest when much is in sight, then come so many in a frame', () => {
    const parts = many(BATCH * 2 + 5)
    const { dress } = drawnNear(parts)
    dress({ view: far, room, rests: false })
    expect(count(parts, 'names')).toBe(0)
    dress({ view: far, room, rests: true })
    for (const worn of [0, BATCH, BATCH * 2, BATCH * 2 + 5]) {
      expect(count(parts, 'names')).toBe(worn)
      nextFrame()
    }
    expect(frames).toHaveLength(0)
  })

  it('leave alone what is out of sight, until it comes into it', () => {
    const parts = [part(0, 0), part(5000, 0)]
    const { dress } = drawnNear(parts)
    dress({ view: far, room, rests: true })
    expect(detailsOf(parts)).toEqual(['names', 'all'])
    dress({ view: { ...far, x: -1400 }, room, rests: true })
    expect(detailsOf(parts)).toEqual(['names', 'names'])
  })

  it('are said by the row of a job under another name than by a node', () => {
    const row: Part = { ...part(0, 0), says: 'rowDetail' }
    drawnNear([row])
    expect(row.el.dataset).toEqual({ rowDetail: 'all' })
  })

  it('are written once for one look', () => {
    const one = part(0, 0)
    const { know, dress } = createDressing()
    know([one])
    for (let i = 0; i < 5; i++) dress({ view: { x: i, y: 0, z: 0.3 }, room, rests: false })
    know([one])
    dress({ view: far, room, rests: true })
    expect(one.said).toEqual(['2.200'])
  })
})
