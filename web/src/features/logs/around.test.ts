import { describe, expect, it } from 'vite-plus/test'
import { aroundIn, flush, lineAt, nearLines, type LineAt } from './around'
import type { LinesAround, LogLine } from './types'

const T = '2026-12-01T10:00:05Z'

const line = (over: Partial<LogLine> = {}): LogLine => ({
  t: T,
  repo: 'acme/web',
  workflow: 'ci',
  run_id: 7,
  attempt: 1,
  job: 'test',
  job_id: 70,
  step: 'Run tests',
  level: 'error',
  text: 'Process completed with exit code 1.',
  ...over,
})

const numbered = (from: number, texts: string[]): LinesAround['lines'] =>
  texts.map((text, i) => ({ n: from + i, text }))

const numbers = (lines: { n: number }[]): number[] => lines.map((l) => l.n)

describe('nearLines', () => {
  const around: LinesAround = {
    from: 125,
    to: 126,
    lines: [
      ...numbered(120, ['one', 'two', 'three', 'four', 'five']),
      { n: 125, text: '##[error]Process completed with exit code 1.' },
      { n: 126, text: '##[endgroup]' },
      ...numbered(127, ['six', 'seven', 'eight', 'nine', 'ten']),
    ],
  }

  it('shows five lines on each side and marks the opened one, which it finds by its text', () => {
    const shown = nearLines(line({ text: '##[error]Process completed with exit code 1.' }), around)
    expect(numbers(shown)).toEqual([120, 121, 122, 123, 124, 125, 127, 128, 129, 130, 131])
    expect(shown.filter((l) => l.own)).toEqual([
      { n: 125, text: 'Process completed with exit code 1.', own: true },
    ])
  })

  it('counts no line that only draws a rule or a frame', () => {
    const texts = [
      'a',
      'b',
      'c',
      'd',
      '   |',
      '=====',
      'FAIL',
      '┌───┐',
      '',
      '--- ***',
      '1 | x',
      '  | ^~~',
      'e',
    ]
    const drawn: LinesAround = { from: 7, to: 7, lines: numbered(1, texts) }
    expect(numbers(nearLines(line({ text: 'FAIL' }), drawn))).toEqual([1, 2, 3, 4, 7, 11, 12, 13])
  })

  it('tells two lines of one moment apart by their number, else by their text', () => {
    const twins: LinesAround = { from: 2, to: 4, lines: numbered(1, ['a', 'FAIL', 'ok', 'FAIL', 'b']) }
    const ownOf = (l: LogLine) => nearLines(l, twins).find((x) => x.own)?.n
    expect(ownOf(line({ text: 'FAIL', n: 4 }))).toBe(4)
    expect(ownOf(line({ text: 'FAIL' }))).toBe(2)
    expect(ownOf(line({ text: 'ok' }))).toBe(3)
  })

  it('finds a line that was cut and shows it whole', () => {
    const long = `Error: ${'x'.repeat(5000)}`
    const cut: LinesAround = { from: 2, to: 2, lines: numbered(1, ['before', long.slice(0, 2048), 'after']) }
    expect(nearLines(line({ text: long }), cut)).toEqual([
      { n: 1, text: 'before', own: false },
      { n: 2, text: long, own: true },
      { n: 3, text: 'after', own: false },
    ])
  })

  it('shows the line alone when the log around it is not known or does not hold it', () => {
    const alone = [{ n: 0, text: 'Process completed with exit code 1.', own: true }]
    expect(nearLines(line())).toEqual(alone)
    expect(nearLines(line(), { from: 0, to: 0, lines: [] })).toEqual(alone)
    expect(nearLines(line(), { from: 2, to: 2, lines: numbered(1, ['a', 'b', 'c']) })).toEqual(alone)
    expect(numbers(nearLines(line({ n: 9 })))).toEqual([9])
  })
})

describe('flush', () => {
  it('takes away the blanks that every row begins with, and no more', () => {
    expect(flush(['    Error: no', '', '      at cart.ts:4'])).toEqual(['Error: no', '', '  at cart.ts:4'])
    expect(flush(['\tFAIL', '        expected 3\n      got 2'])).toEqual(['FAIL', '    expected 3\n  got 2'])
    expect(flush(['a', '  b'])).toEqual(['a', '  b'])
    expect(flush(['  '])).toEqual([''])
  })

  it('leaves out the marks of the runner', () => {
    expect(flush(['##[error]No tests', '##[group]Run go test'])).toEqual(['No tests', 'Run go test'])
  })
})

const asked = (l: LogLine): LineAt => {
  const at = lineAt(l)
  if (!at) throw new Error('a line without a job')
  return at
}

describe('aroundIn', () => {
  const log = Array.from({ length: 20 }, (_, i) =>
    line({ t: `2026-12-01T10:00:${String(i + 10)}Z`, n: i + 1, text: `line ${i + 1}` }),
  )
  it('answers with the lines of the same job around that moment or that number', () => {
    const others = log.map((l) => ({ ...l, job_id: 71 }))
    const tenth = line({ t: '2026-12-01T10:00:19Z' })
    for (const at of [asked(tenth), asked({ ...tenth, t: T, n: 10 })]) {
      const { from, to, lines } = aroundIn([...others, ...log], at)
      expect([from, to]).toEqual([10, 10])
      expect(numbers(lines)).toEqual([5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15])
    }
  })

  it('has no line for another moment', () => {
    expect(aroundIn(log, asked(line({ t: '2026-12-01T11:00:00Z' })))).toEqual({ from: 0, to: 0, lines: [] })
  })
})

describe('lineAt', () => {
  it('asks by the number of the line, and by its time where the number is not known', () => {
    const job = { repo: 'acme/web', id: 7, attempt: 1, job: 70 }
    expect(lineAt(line({ n: 88 }))).toEqual({ ...job, line: 88 })
    expect(lineAt(line())).toEqual({ ...job, at: T })
  })

  it('has no question for a line whose job is not known', () => {
    const { job_id: _, ...rest } = line()
    expect(lineAt(rest)).toBeNull()
  })
})
