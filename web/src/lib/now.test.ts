import { afterEach, beforeEach, describe, expect, it, vi } from 'vite-plus/test'
import { createClock, onPage, pageTime, startTimeAt } from './now'

beforeEach(() => {
  vi.useFakeTimers()
  vi.stubGlobal('document', { hidden: false, addEventListener: () => {}, removeEventListener: () => {} })
})

afterEach(() => {
  vi.useRealTimers()
  vi.unstubAllGlobals()
})

describe('a clock that many follow', () => {
  it('stands as it is when a reader joins, so a list that opens is drawn once', () => {
    const clock = createClock(60_000)
    const first = clock.read()
    const heard = vi.fn()
    clock.subscribe(heard)
    expect(clock.read()).toBe(first)
    vi.advanceTimersByTime(30_000)
    clock.subscribe(() => {})
    expect(clock.read()).toBe(first)
    expect(heard).not.toHaveBeenCalled()
  })

  it('tells everybody the time at every turn', () => {
    const clock = createClock(1000)
    const heard = [vi.fn(), vi.fn()]
    for (const hear of heard) clock.subscribe(hear)
    vi.advanceTimersByTime(2000)
    expect(heard.map((hear) => hear.mock.calls.length)).toEqual([2, 2])
    expect(clock.read()).toBe(Date.now())
  })

  it('rests while nobody follows it', () => {
    const clock = createClock(1000)
    const leave = clock.subscribe(() => {})
    leave()
    expect(vi.getTimerCount()).toBe(0)
    const before = clock.read()
    vi.advanceTimersByTime(5000)
    clock.subscribe(() => {})
    expect(clock.read()).toBe(before)
    vi.advanceTimersByTime(1000)
    expect(clock.read()).toBe(Date.now())
  })
})

describe('the time of a page', () => {
  afterEach(() => startTimeAt(null))

  it('is that of the machine', () => {
    expect(pageTime()).toBe(Date.now())
    expect(onPage(1000)).toBe(1000)
  })

  it('begins where the sample data ends and goes on from there', () => {
    const end = Date.parse('2026-12-18T15:57:40Z')
    const answered = Date.now()
    startTimeAt('2026-12-18T15:57:40Z')
    expect(pageTime()).toBe(end)
    vi.advanceTimersByTime(90_000)
    expect(pageTime()).toBe(end + 90_000)
    expect(onPage(answered)).toBe(end)
  })

  it('is told to everybody who follows a clock', () => {
    startTimeAt('2026-12-18T15:57:40Z')
    const clock = createClock(1000)
    clock.subscribe(() => {})
    vi.advanceTimersByTime(2000)
    expect(clock.read()).toBe(Date.parse('2026-12-18T15:57:42Z'))
  })
})

const ofTheMachine = {
  '../api/ahead.ts': 'when a read may be tried again',
  '../api/answers.ts': 'how long the tab was away and how old an answer is',
  '../app/scroll.ts': 'a key that nobody else has',
  '../app/version.ts': 'when the page was loaded again',
  '../features/extensions/api.ts': 'the time zone of the browser',
  '../features/logs/LinesPanel.tsx': 'the name of a saved file',
  '../ui/sdk/chartTools.tsx': 'the name of a saved file',
  './now.ts': 'the time of the page itself',
}

const sources = import.meta.glob<string>(
  ['../**/*.{ts,tsx}', '!../**/*.test.{ts,tsx}', '!../**/*.fixture.{ts,tsx}'],
  { query: '?raw', import: 'default', eager: true },
)

describe('the clock of the machine', () => {
  it('is read by nobody who shows a time or compares one with data: they read `pageTime` or `useNow`', () => {
    const readers = Object.entries(sources).flatMap(([file, text]) =>
      /\bDate\.now\(\)|\bnew Date\(\)/.test(text) ? [file] : [],
    )
    expect(readers.toSorted()).toEqual(Object.keys(ofTheMachine).toSorted())
  })
})
