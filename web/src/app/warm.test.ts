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
  it('comes one piece at a time, the nearest first', async () => {
    const [a, b] = [piece(), piece()]
    warmWhileIdle(() => [a, b])
    expect([a.asked, b.asked]).toEqual([0, 0])
    await idle()
    expect([a.asked, b.asked]).toEqual([1, 0])
    await idle()
    expect([a.asked, b.asked]).toEqual([1, 1])
    await idle()
    expect(waiting).toEqual([])
  })

  it('follows the page on screen', async () => {
    const [home, run] = [piece(), piece()]
    warmWhileIdle((hash) => (hash === '/run' ? [run, home] : [home, run]))
    vi.stubGlobal('location', { pathname: '/run', search: '' })
    await idle()
    expect([home.asked, run.asked]).toEqual([0, 1])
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
