import { afterEach, beforeEach, describe, expect, it, vi } from 'vite-plus/test'
import type { Loaded } from '../lib/part'
import { warmWhileIdle } from './warm'

type Piece = Loaded & { asked: number }

let waiting: (() => void)[] = []

const piece = (load: () => Promise<void> = async () => undefined): Piece => {
  let here = false
  const p: Piece = {
    asked: 0,
    isWarm: () => here,
    warm: async () => {
      p.asked += 1
      await load()
      here = true
    },
  }
  return p
}

const pieces = (length: number): Piece[] => Array.from({ length }, () => piece())

const idle = async (): Promise<void> => {
  const run = waiting.shift()
  run?.()
  await new Promise((resolve) => setTimeout(resolve))
}

beforeEach(() => {
  waiting = []
  vi.stubGlobal('location', { pathname: '/', search: '' })
  vi.stubGlobal('navigator', {})
  vi.stubGlobal('window', {
    requestIdleCallback: (run: () => void) => waiting.push(run),
    cancelIdleCallback: () => (waiting = []),
  })
})

afterEach(() => vi.unstubAllGlobals())

describe('the code brought while the browser is idle', () => {
  it('comes eight pieces at a time, the nearest first', async () => {
    const all = pieces(10)
    const asked = (): number[] => all.map((p) => p.asked)
    warmWhileIdle(() => all)
    expect(asked()).toEqual([0, 0, 0, 0, 0, 0, 0, 0, 0, 0])
    await idle()
    expect(asked()).toEqual([1, 1, 1, 1, 1, 1, 1, 1, 0, 0])
    await idle()
    expect(asked()).toEqual([1, 1, 1, 1, 1, 1, 1, 1, 1, 1])
    await idle()
    expect(waiting).toEqual([])
  })

  it('waits for the pieces it asked for before it asks for more', async () => {
    let arrive: (() => void) | undefined
    const slow = piece(async () => new Promise<void>((resolve) => (arrive = resolve)))
    warmWhileIdle(() => [slow, ...pieces(8)])
    await idle()
    expect(waiting).toEqual([])
    arrive?.()
    await new Promise((resolve) => setTimeout(resolve))
    expect(waiting).toHaveLength(1)
  })

  it('follows the page on screen', async () => {
    const [home, run] = [pieces(8), pieces(8)]
    warmWhileIdle((at) => (at === '/run' ? [...run, ...home] : [...home, ...run]))
    vi.stubGlobal('location', { pathname: '/run', search: '' })
    await idle()
    expect(home.every((p) => p.asked === 0)).toBe(true)
    expect(run.every((p) => p.asked === 1)).toBe(true)
  })

  it('goes on after a piece that could not be loaded, and does not ask for it for ever', async () => {
    const lost = piece(async () => Promise.reject(new Error('gone')))
    const b = piece()
    warmWhileIdle(() => [lost, b])
    await idle()
    await idle()
    await idle()
    expect([lost.asked, b.asked]).toEqual([1, 1])
    expect(waiting).toEqual([])
  })

  it('stops when it is told to, and never starts for a reader who saves data', async () => {
    const a = piece()
    warmWhileIdle(() => [a])()
    await idle()
    vi.stubGlobal('navigator', { connection: { saveData: true } })
    warmWhileIdle(() => [a])
    await idle()
    expect(a.asked).toBe(0)
  })
})
