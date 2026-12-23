import { describe, expect, it } from 'vite-plus/test'
import type { StepView } from '../../model/types'
import { errorsIn, failuresOf, indexOfLine, onlyStep, parseLog } from './parse'

const step = (number: number, name: string, conclusion: StepView['conclusion'] = 'success'): StepView => ({
  number,
  name,
  status: 'completed',
  conclusion,
  duration_s: 2,
  pct_of_job: 1,
  kind: 'other',
})

const log = (...bodies: string[]): string =>
  `\uFEFF${bodies.map((b, i) => `2026-12-22T19:49:${String(i % 60).padStart(2, '0')}.3835350Z ${b}\n`).join('')}`

const text = log(
  'Current runner version',
  '##[group]Run actions/setup-go@v6',
  'with:',
  '  cache: true',
  '##[endgroup]',
  '/usr/bin/tar: go.mod: Cannot open: File exists',
  '##[error]tar failed',
  '##[group]Run go test ./...',
  'go test ./...',
  'shell: /usr/bin/bash -e {0}',
  '##[endgroup]',
  '--- FAIL: TestPlan (0.00s)',
  '\tplan_test.go:6: got 3, want 2',
  '##[error]Process completed with exit code 1.',
  'Cleaning up orphan processes',
)

const steps = [
  step(1, 'Set up job'),
  step(2, 'Run actions/setup-go@v6'),
  step(3, 'Unit tests', 'failure'),
  step(4, 'Complete job'),
]

const shown = (n: number, parsed = parseLog(text, steps)) => parsed.lines.find((l) => l.n === n)

describe('errorsIn', () => {
  it('counts the errors of a step that failed, and none in a step that passed', () => {
    const { sections, lines } = parseLog(text, steps)
    expect(errorsIn(sections, lines)).toEqual([0, 0, 1, 0])
  })

  it('counts them all where the log does not say what became of its steps', () => {
    const { sections, lines } = parseLog(text)
    expect(errorsIn(sections, lines).reduce((n, e) => n + e, 0)).toBe(2)
  })
})

describe('parseLog', () => {
  const parsed = parseLog(text, steps)

  it('has one part for each step that wrote', () => {
    expect(parsed.sections.map((s) => [s.title, s.to - s.from])).toEqual([
      ['Set up job', 1],
      ['actions/setup-go@v6', 4],
      ['Unit tests', 5],
      ['Complete job', 1],
    ])
  })

  it('keeps the line numbers of the raw log and drops stamps, marks and the first byte order mark', () => {
    expect(shown(1)?.text).toBe('Current runner version')
    expect(shown(7)).toMatchObject({ text: 'tar failed', level: 'error' })
    expect(parsed.lines.some((l) => l.text.includes('##['))).toBe(false)
  })

  it('shows the script as commands and its settings as details', () => {
    expect(shown(9)).toMatchObject({ text: 'go test ./...', level: 'command' })
    expect(shown(10)?.level).toBe('detail')
    expect(shown(3)?.level).toBe('detail')
  })

  it('calls an error a failure only in a step that did not pass', () => {
    expect(shown(7)?.failing).toBe(false)
    expect(shown(12)?.failing).toBe(true)
    expect(shown(14)?.failing).toBe(true)
  })

  it('counts on from the lines that are missing at the start', () => {
    expect(parseLog('a\nb\n', [], 5000).lines.map((l) => l.n)).toEqual([5001, 5002])
  })

  it('shows the group a tool opens as a heading', () => {
    const inside = parseLog(log('##[group]Getting Git version info', 'git version 2.50', '##[endgroup]'))
    expect(inside.lines.map((l) => [l.text, l.level])).toEqual([
      ['Getting Git version info', 'group'],
      ['git version 2.50', 'plain'],
    ])
  })
})

describe('onlyStep', () => {
  it('keeps the lines of the step with their numbers in the whole log', () => {
    const part = onlyStep(parseLog(text, steps), 3)
    expect(part.lines.map((l) => l.n)).toEqual([9, 10, 12, 13, 14])
    expect(part.lines.every((l) => l.section === 0)).toBe(true)
    expect(part.sections).toMatchObject([{ index: 0, title: 'Unit tests', from: 0, to: 5 }])
  })

  it('is empty for a step that wrote nothing', () => {
    expect(onlyStep(parseLog(text, steps), 90)).toEqual({ lines: [], sections: [] })
  })
})

describe('failuresOf', () => {
  const { lines } = parseLog(text, steps)

  it('stops once at each block of lines that read as a failure', () => {
    expect(failuresOf(lines).map((i) => lines[i]?.n)).toEqual([12, 14])
  })

  it('goes to the lines the diagnosis names', () => {
    expect(failuresOf(lines, [13]).map((i) => lines[i]?.n)).toEqual([13])
  })

  it('does not send the reader to a named line the log does not have', () => {
    expect(failuresOf(lines, [900]).map((i) => lines[i]?.n)).toEqual([12, 14])
  })
})

describe('indexOfLine', () => {
  const { lines } = parseLog(text, steps)

  it('finds a line, and the next one for a number that was a mark', () => {
    expect(lines[indexOfLine(lines, 12)]?.n).toBe(12)
    expect(lines[indexOfLine(lines, 8)]?.n).toBe(9)
  })
})
