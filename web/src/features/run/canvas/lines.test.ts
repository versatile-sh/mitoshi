import { describe, expect, it } from 'vite-plus/test'
import { linePaths } from './lines'

describe('the thin lines of a folded matrix', () => {
  it('are one path for each colour, however many jobs there are', () => {
    const jobs = Array.from({ length: 256 }, () => [
      { tone: 'idle' as const, x: 0, width: 4 },
      { tone: 'work' as const, x: 5, width: 20 },
    ])
    expect(linePaths(jobs, 1).map(([tone]) => tone)).toEqual(['idle', 'work'])
  })

  it('put every job on a line of its own', () => {
    const jobs = [[{ tone: 'work' as const, x: 1, width: 2 }], [{ tone: 'work' as const, x: 3.26, width: 4 }]]
    expect(linePaths(jobs, 3)).toEqual([['work', 'M1 1.5h2M3.3 4.5h4']])
  })

  it('draw a failure on top of everything', () => {
    const jobs = [
      [
        { tone: 'fail' as const, x: 0, width: 5 },
        { tone: 'wait' as const, x: 0, width: 5 },
        { tone: 'miss' as const, x: 0, width: 5 },
      ],
    ]
    expect(linePaths(jobs, 1).map(([tone]) => tone)).toEqual(['wait', 'miss', 'fail'])
  })
})
