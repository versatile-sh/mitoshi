import { describe, expect, it } from 'vite-plus/test'
import { readFailures } from './report'

describe('readFailures', () => {
  it('reads an answer that is not one as nothing known', () => {
    for (const body of [null, 'x', 7, [], {}, { causes: 'x', runs: 3, coverage: [] }])
      expect(readFailures(body)).toEqual({ causes: [], runs: [], reading: 0, pending: 0 })
  })

  it('files a kind it does not know under unknown', () => {
    const { causes } = readFailures({ causes: [{ kind: 'moon', title: 'x' }, { kind: 'toString' }] })
    expect(causes.map((c) => c.kind)).toEqual(['unknown', 'unknown'])
  })

  it('leaves out a hit that points at no cause', () => {
    const { runs } = readFailures({
      causes: [{ kind: 'test', title: 'x' }],
      runs: [
        {
          repo: 'o/a',
          id: 1,
          attempt: 1,
          read: true,
          hits: [{ cause: 0, jobs: ['a'], lines: [12, 40] }, { cause: 1 }, { cause: -1 }, { cause: 'x' }, {}],
        },
      ],
    })
    expect(runs[0]?.hits).toEqual([{ cause: 0, jobs: ['a'], lines: [12, 40], flaky: false }])
  })
})
