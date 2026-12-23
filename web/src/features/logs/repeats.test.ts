import { describe, expect, it } from 'vite-plus/test'
import { jobsOf, repeatsOf, shapeOf } from './repeats'
import type { LogLine } from './types'

const line = (text: string, over: Partial<LogLine> = {}): LogLine => ({
  t: '2026-12-18T10:00:00Z',
  repo: 'o/a',
  workflow: 'ci',
  run_id: 1,
  attempt: 1,
  job: 'test',
  step: 'Run tests',
  level: 'error',
  text,
  ...over,
})

describe('shapeOf', () => {
  it.each([
    ['--- FAIL: TestStore (0.42s)', '--- FAIL: TestStore (*s)'],
    ['took 1,204.5 ms at 12:30:01', 'took * ms at *'],
    ['commit 9f2ab31c0d failed', 'commit * failed'],
    ['id 3f2504e0-4f89-41d3-9a0c-0305e82c3301 gone', 'id * gone'],
    ['##[error]Process completed with exit code 2.', 'Process completed with exit code *.'],
    ['first line\nsecond 7', 'first line'],
    ['defaced facade', 'defaced facade'],
  ])('reads %j as %j', (text, want) => {
    expect(shapeOf(text)).toBe(want)
  })

  it('stays quick on a line made to be slow, whatever else the machine does meanwhile', () => {
    const tries = Array.from({ length: 5 }, () => {
      const started = performance.now()
      shapeOf('a'.repeat(500_000))
      shapeOf('1.'.repeat(250_000))
      shapeOf('0'.repeat(500_000))
      return performance.now() - started
    })
    expect(Math.min(...tries)).toBeLessThan(200)
  })
})

describe('jobsOf', () => {
  it('names each job once, by its newest line', () => {
    const newest = line('again', { t: '2026-12-18T12:00:00Z' })
    const other = line('again', { job: 'lint' })
    expect(jobsOf([newest, line('again'), other, line('again', { run_id: 2 })])).toEqual([
      newest,
      other,
      line('again', { run_id: 2 }),
    ])
  })
})

describe('repeatsOf', () => {
  it('joins lines that differ only in numbers, the most repeated first', () => {
    const out = repeatsOf([
      line('timeout after 31 s', { repo: 'o/b', t: '2026-12-18T12:00:00Z' }),
      line('no such file'),
      line('timeout after 30 s'),
    ])
    expect(out.map((r) => [r.sample.text, r.lines.length, r.repos])).toEqual([
      ['timeout after 31 s', 2, ['o/b', 'o/a']],
      ['no such file', 1, ['o/a']],
    ])
  })

  it('keeps an error apart from a warning with the same words', () => {
    expect(repeatsOf([line('low disk'), line('low disk', { level: 'warn' })])).toHaveLength(2)
  })

  it('puts the exit code that every failed step prints last', () => {
    const out = repeatsOf([
      line('##[error]Process completed with exit code 1.'),
      line('Error: Process completed with exit code 2.'),
      line('Process completed with exit code 1.'),
      line('undefined: money.Round'),
    ])
    expect(out[0]?.sample.text).toBe('undefined: money.Round')
    expect(out).toHaveLength(3)
  })

  it('leaves blank lines out', () => {
    expect(repeatsOf([line('   '), line('')])).toEqual([])
  })
})
