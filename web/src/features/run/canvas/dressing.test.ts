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

describe('the text and the details of the canvas', () => {
  it('follow the hand while little is in sight', () => {
    const parts = many(BATCH)
    const { know, dress } = createDressing()
    know(parts)
    dress({ view: far, room, rests: false })
    expect(new Set(detailsOf(parts))).toEqual(new Set(['names']))
    expect(frames).toHaveLength(0)
  })

  it('wait for the hand to rest when much is in sight, then come so many in a frame', () => {
    const parts = many(BATCH * 2 + 5)
    const { know, dress } = createDressing()
    know(parts)
    dress({ view: far, room, rests: false })
    expect(detailsOf(parts).filter(Boolean)).toHaveLength(0)
    dress({ view: far, room, rests: true })
    const inFrames = [0, BATCH, BATCH * 2, BATCH * 2 + 5]
    for (const worn of inFrames) {
      expect(detailsOf(parts).filter(Boolean)).toHaveLength(worn)
      nextFrame()
    }
    expect(frames).toHaveLength(0)
  })

  it('are all there at the first draw, whatever is in sight', () => {
    const parts = many(BATCH * 3)
    const { know, dress } = createDressing()
    know(parts)
    dress({ view: far, room, rests: true }, Infinity)
    expect(detailsOf(parts).filter(Boolean)).toHaveLength(BATCH * 3)
  })

  it('leave alone what is out of sight, until it comes into it', () => {
    const [here, there] = [part(0, 0), part(5000, 0)]
    const { know, dress } = createDressing()
    know([here, there])
    dress({ view: near, room, rests: true })
    expect(detailsOf([here, there])).toEqual(['all', undefined])
    dress({ view: { x: -4800, y: 0, z: 1 }, room, rests: true })
    expect(detailsOf([here, there])).toEqual(['all', 'all'])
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
