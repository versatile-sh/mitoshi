import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vite-plus/test'
import { barPaths, RunBars } from './RunBars'
import type { RepoHistory } from './history'

const history = (over: Partial<RepoHistory> = {}): RepoHistory => ({
  finished: [0, 2, 4, 1],
  failed: [0, 0, 1, 1],
  p50_s: [null, 60, 60, 60],
  main: { workflow: 'ci', runs: 7, p50_s: 60 },
  ...over,
})

const starts = (path: string): number[] => [...path.matchAll(/M([\d.]+) /g)].map((m) => Number(m[1]))
const widths = (path: string): Set<string> => new Set([...path.matchAll(/h([\d.]+)V/g)].map((m) => m[1]!))

describe('barPaths', () => {
  it('stands what passed on what failed and marks an empty slot', () => {
    const { passed, failed, none } = barPaths(history())
    expect(starts(none)).toHaveLength(1)
    expect(starts(passed)).toHaveLength(2)
    expect(starts(failed)).toHaveLength(2)
  })

  it('gives every row the same places and one width, however few its runs are', () => {
    const busy = barPaths(history({ finished: [9, 9, 9, 9], failed: [9, 9, 9, 9] })).failed
    const quiet = barPaths(history({ finished: [0, 0, 1, 0], failed: [0, 0, 1, 0] })).failed
    expect(starts(busy)).toContain(starts(quiet)[0])
    expect(widths(busy)).toEqual(widths(quiet))
    expect(widths(busy).size).toBe(1)
  })

  it('draws nothing where the runs are not held', () => {
    const { none, passed } = barPaths(history({ from: 2 }))
    expect(starts(none)).toHaveLength(0)
    expect(starts(passed)).toHaveLength(1)
  })

  it('keeps one failure among many runs in sight', () => {
    const { failed } = barPaths(history({ finished: [500], failed: [1] }))
    expect(failed).toContain('18.00h')
  })
})

describe('RunBars', () => {
  it('says its totals to a screen reader', () => {
    const html = renderToStaticMarkup(
      <RunBars history={history()} window={{ since: '2026-12-04T00:00:00Z', slot_s: 86_400, slots: 4 }} />,
    )
    expect(html).toContain('aria-label="7 finished runs, 2 failed"')
  })
})
