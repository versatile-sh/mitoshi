import { describe, expect, it } from 'vite-plus/test'
import type { StepView } from '../../model/types'
import { parseLog } from './parse'
import { cutLog, stepRanges } from './stepLines'

const step = (number: number, name: string, over: Partial<StepView> = {}): StepView => ({
  number,
  name,
  status: 'completed',
  conclusion: 'success',
  started_at: '2026-12-22T19:49:44Z',
  completed_at: '2026-12-22T19:49:46Z',
  duration_s: 2,
  pct_of_job: 1,
  kind: 'other',
  ...over,
})

const log = (...bodies: string[]): string =>
  bodies.map((b, i) => `2026-12-22T19:49:${String(i % 60).padStart(2, '0')}.3835350Z ${b}\n`).join('')

const text = log(
  'Current runner version',
  '##[group]Operating System',
  'macOS',
  '##[endgroup]',
  '##[group]Run actions/checkout@v7',
  'with:',
  '##[endgroup]',
  '##[group]Getting Git version info',
  '[command]git version',
  '##[endgroup]',
  '##[group]Run go build ./cmd/vtc',
  'shell: bash',
  '##[endgroup]',
  '##[error]no space left',
  'Post job cleanup.',
  'Removing auth',
  'Cleaning up orphan processes',
)

const steps = [
  step(1, 'Set up job'),
  step(2, 'Run actions/checkout@v7'),
  step(3, 'Only on Windows', { conclusion: 'skipped' }),
  step(4, 'Build vtc from this commit', { conclusion: 'failure' }),
  step(9, 'Post Run actions/checkout@v7'),
  step(10, 'Complete job'),
]

describe('stepRanges', () => {
  const ranges = stepRanges(text, steps)

  it('gives each step its lines, also when the log names it by its command', () => {
    expect(Object.fromEntries(ranges)).toEqual({
      1: { from: 1, to: 4 },
      2: { from: 5, to: 10 },
      4: { from: 11, to: 14 },
      9: { from: 15, to: 16 },
      10: { from: 17, to: 17 },
    })
  })

  it('has nothing for a step that was skipped', () => {
    expect(ranges.has(3)).toBe(false)
  })

  it('gives the last step the rest when the log starts more commands than there are steps', () => {
    const few = stepRanges(text, steps.slice(0, 2))
    expect(few.get(2)).toEqual({ from: 5, to: 17 })
  })

  it('finds the steps by their names when the log does not start each of them', () => {
    const partial = log(
      '##[group]Set up job',
      '##[endgroup]',
      '##[group]Build vtc from this commit',
      '##[endgroup]',
      'built',
      '##[group]Complete job',
      '##[endgroup]',
    )
    const found = stepRanges(partial, steps)
    expect(found.get(1)).toEqual({ from: 1, to: 2 })
    expect(found.get(4)).toEqual({ from: 3, to: 5 })
    expect(found.get(10)).toEqual({ from: 6, to: 7 })
    expect(found.has(2)).toBe(false)
  })

  it('ignores commands inside a composite action', () => {
    const nested = log(
      'Current runner version',
      '##[group]Run ./.github/actions/web',
      '##[endgroup]',
      '##[start-action display=Install]',
      '##[group]Run pnpm install',
      '##[endgroup]',
      '##[end-action]',
      '##[group]Run pnpm build',
      '##[endgroup]',
    )
    const found = stepRanges(nested, [step(1, 'Set up job'), step(2, 'Web'), step(3, 'Build')])
    expect(found.get(2)).toEqual({ from: 2, to: 7 })
    expect(found.get(3)).toEqual({ from: 8, to: 9 })
  })
})

describe('cutLog', () => {
  const parsed = parseLog(text)

  it('keeps the lines of the step with their numbers in the whole log', () => {
    const part = cutLog(parsed, { from: 11, to: 14 })
    expect(part.lines.map((l) => [l.n, l.text])).toEqual([
      [12, 'shell: bash'],
      [14, 'no space left'],
    ])
    expect(part.lines.every((l) => l.section === 0)).toBe(true)
  })

  it('numbers its own sections from zero', () => {
    const part = cutLog(parsed, { from: 5, to: 10 })
    expect(part.sections).toEqual([
      { index: 0, title: 'Run actions/checkout@v7', from: 0, to: 1 },
      { index: 1, title: 'Getting Git version info', from: 1, to: 2 },
    ])
  })

  it('is empty outside of the log', () => {
    expect(cutLog(parsed, { from: 90, to: 99 })).toEqual({ lines: [], sections: [] })
  })
})
