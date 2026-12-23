import { afterEach, beforeEach, describe, expect, it, vi } from 'vite-plus/test'
import { bring, lostStore } from './bring'

const FILE = 'https://x/assets/A-1.js'
const script = () => new TypeError(`Failed to fetch dynamically imported module: ${FILE}`)
const styles = () => new Error('Unable to preload CSS for /assets/A-1.css')
const never = (e: () => Error) => vi.fn((): Promise<string> => Promise.reject(e()))

const sources = Object.entries(
  import.meta.glob<string>(['../**/*.ts', '../**/*.tsx', '!../**/*.test.ts', '!../**/*.test.tsx'], {
    query: '?raw',
    import: 'default',
    eager: true,
  }),
)

describe('a piece of the app that comes late', () => {
  beforeEach(() => {
    vi.useFakeTimers()
    lostStore.set(null)
  })
  afterEach(() => void vi.useRealTimers())

  it('has its styles asked for again when the connection dropped on their way', async () => {
    const load = vi.fn(async () => 'code').mockRejectedValueOnce(styles())
    const code = bring(load)
    await vi.runAllTimersAsync()
    await expect(code).resolves.toBe('code')
    expect(load).toHaveBeenCalledTimes(2)
    expect(lostStore.get()).toBeNull()
  })

  it('is lost for this page when its script never arrived, and fails without a wait', async () => {
    const load = never(script)
    await expect(bring(load)).rejects.toThrow('Failed to fetch dynamically imported module')
    expect(load).toHaveBeenCalledTimes(1)
    expect(lostStore.get()).toEqual({ file: FILE, wanted: true })
  })

  it('stays wanted once somebody waited for it, whatever is brought ahead later', async () => {
    await expect(bring(never(script), false)).rejects.toThrow('module')
    expect(lostStore.get()).toEqual({ file: FILE, wanted: false })
    await expect(bring(never(script))).rejects.toThrow('module')
    await expect(bring(never(script), false)).rejects.toThrow('module')
    expect(lostStore.get()?.wanted).toBe(true)
  })

  it('names the file of styles that never arrive', async () => {
    const code = expect(bring(never(styles))).rejects.toThrow('Unable to preload CSS')
    await vi.runAllTimersAsync()
    await code
    expect(lostStore.get()?.file).toBe('/assets/A-1.css')
  })

  it('is not lost when it arrived and broke', async () => {
    await expect(bring(never(() => new Error('x is undefined')))).rejects.toThrow('x is undefined')
    expect(lostStore.get()).toBeNull()
  })
})

describe('the ways to load code late', () => {
  it('are the parts of the pages and what an answer of the assistant is drawn with; a control of the kit never waits in a Suspense, which React holds for 300 ms', () => {
    const lazies = sources
      .filter(([, text]) => /\blazy\(/.test(text))
      .map(([file]) => file.replace(/^\.\.?\//, ''))
    expect(lazies.toSorted()).toEqual(['genui/registry.ts', 'part.ts'])
  })
})
