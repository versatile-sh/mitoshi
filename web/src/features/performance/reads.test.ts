import { describe, expect, it } from 'vite-plus/test'
import { colorsOf } from './colors'
import { toProblem } from '../../lib/problem'
import { askAgainIn, partialLine, readReads, readSampled, readsLine, sampledLine, untilRead } from './reads'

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
      'The jobs of 5 of 9 runs were read, 3 still loading, 1 could not be read. The others count like the read runs of their workflow.',
    )
  })

  it('says it plainly when none was read', () => {
    expect(sampledLine(readSampled({ runs_considered: 9, runs_failed: 9 }))).toBe(
      'None of the 9 runs could be read.',
    )
    expect(sampledLine(readSampled({ runs_considered: 9, runs_failed: 2, pending: 7 }))).toBe(
      'None of the 9 runs was read yet, 7 still loading, 2 could not be read.',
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

  describe('with an answer that holds nothing because a part could not be read', () => {
    const reason = 'GitHub did not answer in time.'
    const answer = (rows: number[], unavailable: number, retry_after_s?: number) => ({
      rows,
      reads: readReads({ repositories: 1, unavailable, reason, retry_after_s }),
    })
    const seen = (data: ReturnType<typeof answer>) =>
      untilRead(
        { data, isLoading: false, isError: false, error: undefined },
        () => false,
        (d) => (empty(d) ? d.reads : null),
      )

    it('is a failure that says why, not a page without rows', () => {
      const late = seen(answer([], 1, 40))
      expect(late).toMatchObject({ data: undefined, isError: true, isLoading: false })
      expect(toProblem(late.error)).toMatchObject({
        code: 'unread',
        title: '1 repository could not be read',
        detail: reason,
        status: 0,
        retryAfterS: 40,
      })
    })
    it('names no time where another try would end the same', () => {
      expect(toProblem(seen(answer([], 1)).error).retryAfterS).toBeNull()
    })
    it('stays the same failure until another answer comes', () => {
      const data = answer([], 1, 40)
      expect(seen(data).error).toBe(seen(data).error)
      expect(seen(answer([], 1, 40)).error).not.toBe(seen(data).error)
    })
    it('shows the rows there are, and an empty answer where everything was read', () => {
      for (const data of [answer([1], 1, 40), answer([], 0)])
        expect(seen(data)).toMatchObject({ data, isError: false })
    })
  })
})

const again = (retry_after_s?: number) => readReads({ unavailable: 1, retry_after_s })

describe('askAgainIn', () => {
  it('asks shortly while something is on its way', () => {
    expect(askAgainIn(1, [again(40)])).toBe(2000)
  })
  it('asks when the first of what could not be read is tried again', () => {
    expect(askAgainIn(0, [again(40), undefined, again(15), again()])).toBe(15_000)
  })
  it('never asks where nothing would change', () => {
    expect(askAgainIn(0, [again(), undefined])).toBe(0)
    expect(askAgainIn(0, [])).toBe(0)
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
