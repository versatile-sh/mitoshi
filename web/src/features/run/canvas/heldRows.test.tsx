import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vite-plus/test'
import { createExternalStore } from '../../../lib/externalStore'
import type { JobView } from '../../../model/types'
import { buildChart } from '../chart'
import { job, view } from '../testViews'
import { entriesOf, jobKey, topsOf, type Entry } from '../timeline'
import { planOf } from './plan'
import { FIRST_ROWS, markPaths, nextHeld, rowsToDraw, saidOf, wantedRows, type Held } from './heldRows'
import { TimeRows } from './TimeRows'

const USUAL = 30

const single = (count: number, over: (i: number) => Partial<JobView> = () => ({})): JobView[] =>
  Array.from({ length: count }, (_, i) =>
    job({ id: i + 1, name: `job ${i + 1}`, conclusion: 'success', ...over(i) }),
  )

const legs = (count: number): JobView[] =>
  single(count, (i) => ({ name: `race (${i + 1})`, group: 'race', index: i + 1 }))

const entriesFor = (jobs: JobView[], open: string[] = []): Entry[] =>
  entriesOf(buildChart(view(jobs, 'completed'), 0, false), planOf(jobs, { nodes: [], edges: [] }).boxes, {
    groups: { open, shut: [] },
    steps: new Set(),
  })

const range = (from: number, to: number): number[] => Array.from({ length: to - from }, (_, i) => from + i)

const reached = (held: Held, wanted: readonly number[]): number => {
  let frames = 0
  for (let now = held; now.length !== wanted.length; frames++) now = nextHeld(now, wanted)
  return frames
}

const said = (jobs: JobView[], row: number, open: string[] = []) => {
  const entries = entriesFor(jobs, open)
  return saidOf(entries, topsOf(entries, USUAL), row, false)
}

const listOf = (count: number, always: string[] = []): string[] => {
  const markup = renderToStaticMarkup(
    <TimeRows
      stage={{ held: createExternalStore(FIRST_ROWS), dress: () => undefined }}
      entries={entriesFor(single(count))}
      always={always}
    >
      {(entry, at) => <li key={entry.key}>{at}</li>}
    </TimeRows>,
  )
  return [...markup.matchAll(/<li>(\d+)<\/li>/g)].map((m) => m[1] ?? '')
}

describe('what the rows say', () => {
  it('follows their height, on two lines from 44 px on', () => {
    expect(said(single(1), 30)).toEqual([{ words: 'all', two: false }])
    expect(said(single(1), 44)).toEqual([{ words: 'all', two: true }])
    expect(said(single(1), 12)).toEqual([{ words: 'name', two: false }])
    expect(said(single(1), 3)).toEqual([{ words: 'mark', two: false }])
  })

  it('leaves more to a folded matrix, whose row is higher than the others', () => {
    const [group, other] = said([...legs(100), ...single(1, () => ({ id: 900 }))], 5)
    expect(group?.words).toBe('line')
    expect(other?.words).toBe('mark')
  })

  it('says all of a folded matrix only where the rows around it say all', () => {
    const run = [...legs(7), ...single(1, () => ({ id: 900 }))]
    expect(said(run, 30).map((s) => s.words)).toEqual(['all', 'all'])
    expect(said(run, 29).map((s) => s.words)).toEqual(['line', 'line'])
  })

  it('puts the notes on a line of their own in every row or in none, however high a folded matrix is', () => {
    const run = [...legs(7), ...single(1, () => ({ id: 900 }))]
    expect(said(run, 43).map((s) => s.two)).toEqual([false, false])
    expect(said(run, 44).map((s) => s.two)).toEqual([true, true])
  })

  it('says as much of a folded matrix as of the others where the names stand above the bars', () => {
    const entries = entriesFor([...legs(100), ...single(1, () => ({ id: 900 }))])
    const words = (row: number) => saidOf(entries, topsOf(entries, USUAL), row, true).map((s) => s.words)
    expect(words(44)).toEqual(['all', 'all'])
    expect(words(30)).toEqual(['line', 'line'])
    expect(words(8)).toEqual(['mark', 'mark'])
  })

  it('is the name of an open matrix once, beside its low rows', () => {
    const entries = entriesFor(legs(20))
    const [group] = entries
    if (group?.type !== 'group') throw new Error('the run has no matrix')
    const [name, first] = said(legs(20), 3, [group.lane.key])
    expect(name?.words).toBe('block')
    expect(first?.words).toBe('mark')
  })
})

describe('the rows that are elements', () => {
  const entries = entriesFor(single(300))
  const tops = topsOf(entries, USUAL)
  const usual = saidOf(entries, tops, USUAL, false)
  const low = saidOf(entries, tops, 3, false)

  it('are those in sight and a few beyond while they have words', () => {
    expect(wantedRows(usual, { first: 100, last: 120 }, null)).toEqual(range(92, 129))
    expect(wantedRows(usual, { first: 0, last: 20 }, null)[0]).toBe(0)
    expect(wantedRows(usual, { first: 290, last: 299 }, null).at(-1)).toBe(299)
  })

  it('are only the one under the pointer once they are too low for words', () => {
    expect(wantedRows(low, { first: 0, last: 299 }, null)).toEqual([])
    expect(wantedRows(low, { first: 0, last: 299 }, 41)).toEqual([41])
  })

  it('come in parts, the middle of what is in sight first, and go at once', () => {
    const wanted = range(100, 200)
    const next = nextHeld([], wanted)
    expect(next).toHaveLength(24)
    expect(next).toContain(150)
    expect(reached([], wanted)).toBe(5)
    expect(nextHeld(wanted, range(150, 170))).toEqual(range(150, 170))
  })

  it('stay the same list while nothing changes, so that nothing is drawn again', () => {
    const held = range(10, 40)
    expect(nextHeld(held, range(10, 40))).toBe(held)
  })

  it('are all rows of a run of up to 80, wherever the reader looks', () => {
    expect(rowsToDraw(80, [], [])).toHaveLength(80)
    expect(rowsToDraw(81, [3, 4], [])).toEqual([3, 4])
  })

  it('always hold the row of the keyboard and the picked one, in their order', () => {
    expect(rowsToDraw(300, [50, 51], [200, 7])).toEqual([7, 50, 51, 200])
    expect(rowsToDraw(300, [50, 299], [-1, 50, 300])).toEqual([50, 299])
  })
})

describe('the marks of the states', () => {
  const entries = entriesFor(single(3, (i) => (i === 1 ? { conclusion: 'failure' } : {})))
  const tops = topsOf(entries, USUAL)
  const boxes = (row: number, isHeld: (i: number) => boolean): [string, number][] => {
    const words = saidOf(entries, tops, row, false)
    const paths = markPaths(entries, tops, words, { first: 0, last: 3, isHeld }, { row, dot: 1 }, false)
    return [...paths].map(([tone, d]) => [tone, d.split('M').length - 1])
  }

  it('are drawn for every row that is too low to say its own', () => {
    expect(new Map(boxes(3, () => true))).toEqual(
      new Map([
        ['ok', 2],
        ['danger', 1],
      ]),
    )
  })

  it('stand for a row with words only until it is an element', () => {
    expect(boxes(USUAL, () => true)).toEqual([])
    expect(boxes(USUAL, (i) => i !== 1)).toEqual([['danger', 1]])
  })
})

describe('TimeRows', () => {
  it('draws a usual run whole and a large one in part', () => {
    expect(listOf(60)).toHaveLength(60)
    expect(listOf(300)).toHaveLength(FIRST_ROWS.length)
  })

  it('keeps the rows it is told to, far away as they are', () => {
    expect(listOf(300, [jobKey(250)]).at(-1)).toBe('249')
  })
})
