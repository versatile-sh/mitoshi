import { describe, expect, it } from 'vite-plus/test'
import { colorsOf } from './colors'
import { partialLine, readReads, readSampled, readsLine, sampledLine, untilRead } from './reads'

describe('readsLine', () => {
  it('says nothing when every repository was read', () => {
    expect(readsLine(readReads({ repositories: 9, read: 9 }))).toBe('')
  })
  it('says what is loading, what could not be read and why, and what was left out', () => {
    const r = readReads({ repositories: 60, pending: 2, unavailable: 1, skipped: 10, reason: 'No access.' })
    expect(readsLine(r)).toBe(
      '2 repositories still loading. 1 repository could not be read: No access. 10 repositories past the limit of one page were left out.',
    )
  })
  it('reads an answer that is not one as nothing', () => {
    for (const v of [null, 'x', [], 7]) expect(readReads(v)).toMatchObject({ repositories: 0, reason: '' })
  })
})

describe('sampledLine', () => {
  it('tells all of the runs from some of them', () => {
    expect(sampledLine(readSampled({}))).toBe('')
    expect(sampledLine(readSampled({ runs_considered: 5, runs_analysed: 5 }))).toBe(
      'The jobs of all 5 runs were read.',
    )
    expect(
      sampledLine(readSampled({ runs_considered: 9, runs_analysed: 5, runs_failed: 1, pending: 3 })),
    ).toBe(
      'The jobs of 5 of 9 runs were read, 3 still loading, 1 could not be read; the others count as the runs of their workflow that were read.',
    )
  })
})

describe('partialLine', () => {
  it('is empty when the window is whole', () => {
    expect(partialLine(null, String)).toBe('')
    expect(partialLine('2026-12-02', (d) => `<${d}>`)).toContain('<2026-12-02>')
  })
})

const empty = (d: { rows: number[] }): boolean => d.rows.length === 0

describe('untilRead', () => {
  it('keeps a page loading while its answer is empty because GitHub has not given it', () => {
    expect(untilRead({ data: { rows: [] }, isLoading: false }, empty)).toEqual({
      data: undefined,
      isLoading: true,
    })
  })
  it('passes on every other state as it is', () => {
    const full = { data: { rows: [1] }, isLoading: false }
    const failed = { data: undefined, isLoading: false, error: 'no' }
    expect(untilRead(full, empty)).toBe(full)
    expect(untilRead(failed, empty)).toBe(failed)
  })
})

describe('colorsOf', () => {
  it('gives a name the same colour whatever its rank', () => {
    const a = colorsOf(['web', 'api', 'docs'])
    const b = colorsOf(['docs', 'web', 'api', 'web'])
    for (const [name, color] of a) expect(b.get(name)).toBe(color)
    expect(b.size).toBe(3)
    expect(new Set(a.values()).size).toBe(3)
  })
})
