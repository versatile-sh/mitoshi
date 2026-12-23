import { describe, expect, it } from 'vite-plus/test'
import type { StepView } from '../../model/types'
import { cutSteps } from './stepLines'

const at = (second: number): string => `2026-12-22T19:49:${String(second).padStart(2, '0')}Z`

const step = (number: number, name: string, second: number, over: Partial<StepView> = {}): StepView => ({
  number,
  name,
  status: 'completed',
  conclusion: 'success',
  started_at: at(second),
  completed_at: at(second + 1),
  duration_s: 1,
  pct_of_job: 1,
  kind: 'other',
  ...over,
})

type Row = readonly [second: number, text: string]

const cut = (rows: readonly Row[], steps: readonly StepView[], headless = false): string[] =>
  cutSteps(
    rows.map(([, text]) => text),
    rows.map(([second]) => at(second).slice(0, 19)),
    steps,
    headless,
  ).map((c) => `${c.step?.number ?? '-'} ${c.title}: ${c.from}-${c.to}`)

const rows: Row[] = [
  [0, 'Current runner version'],
  [0, '##[group]Operating System'],
  [0, 'macOS'],
  [0, '##[endgroup]'],
  [2, '##[group]Run actions/checkout@v7'],
  [2, 'with:'],
  [2, '##[endgroup]'],
  [3, '##[group]Getting Git version info'],
  [3, '[command]git version'],
  [3, '##[endgroup]'],
  [6, '##[group]Run go build ./cmd/vtc'],
  [6, 'shell: bash'],
  [6, '##[endgroup]'],
  [8, '##[error]no space left'],
  [9, 'Post job cleanup.'],
  [9, 'Removing auth'],
  [10, 'Cleaning up orphan processes'],
]

const steps = [
  step(1, 'Set up job', 0),
  step(2, 'Run actions/checkout@v7', 2),
  step(3, 'Only on Windows', 6, { conclusion: 'skipped' }),
  step(4, 'Build vtc from this commit', 6, { conclusion: 'failure' }),
  step(9, 'Post Run actions/checkout@v7', 9),
  step(10, 'Complete job', 10),
]

describe('cutSteps', () => {
  it('gives each step its lines, also when the log names it by its command', () => {
    expect(cut(rows, steps)).toEqual([
      '1 Set up job: 0-4',
      '2 actions/checkout@v7: 4-10',
      '4 Build vtc from this commit: 10-14',
      '9 Post actions/checkout@v7: 14-16',
      '10 Complete job: 16-17',
    ])
  })

  it('has nothing for a step that was skipped', () => {
    expect(cut(rows, steps).some((c) => c.startsWith('3 '))).toBe(false)
  })

  it('gives the last step the rest when the log starts more commands than there are steps', () => {
    expect(cut(rows, steps.slice(0, 2))).toEqual(['1 Set up job: 0-4', '2 actions/checkout@v7: 4-17'])
  })

  it('finds the steps by their names when the log does not start each of them', () => {
    const partial: Row[] = [
      [0, '##[group]Set up job'],
      [0, '##[endgroup]'],
      [6, '##[group]Build vtc from this commit'],
      [6, '##[endgroup]'],
      [7, 'built'],
      [10, '##[group]Complete job'],
      [10, '##[endgroup]'],
    ]
    expect(cut(partial, steps)).toEqual([
      '1 Set up job: 0-2',
      '4 Build vtc from this commit: 2-5',
      '10 Complete job: 5-7',
    ])
  })

  it('ignores commands inside a composite action', () => {
    const nested: Row[] = [
      [0, 'Current runner version'],
      [1, '##[group]Run ./.github/actions/web'],
      [1, '##[endgroup]'],
      [1, '##[start-action display=Install]'],
      [2, '##[group]Run pnpm install'],
      [2, '##[endgroup]'],
      [3, '##[end-action]'],
      [5, '##[group]Run pnpm build'],
      [5, '##[endgroup]'],
    ]
    expect(cut(nested, [step(1, 'Set up job', 0), step(2, 'Web', 1), step(3, 'Build', 5)])).toEqual([
      '1 Set up job: 0-1',
      '2 Web: 1-7',
      '3 Build: 7-9',
    ])
  })

  it('does not take a command that a script prints for the next step', () => {
    const printed: Row[] = [
      [0, 'Current runner version'],
      [1, '##[group]Run ./check.sh'],
      [1, '##[endgroup]'],
      [2, '##[group]Run the linter'],
      [4, '##[group]Run the tests'],
      [30, '##[group]Run ./publish.sh'],
    ]
    expect(cut(printed, [step(1, 'Set up job', 0), step(2, 'Check', 1), step(3, 'Publish', 30)])).toEqual([
      '1 Set up job: 0-1',
      '2 Check: 1-5',
      '3 Publish: 5-6',
    ])
  })

  it('finds the steps that start and stop the service containers', () => {
    const services: Row[] = [
      [0, 'Current runner version'],
      [2, '##[group]Checking docker version'],
      [3, '##[group]Starting postgres service container'],
      [8, '##[group]Run go test ./...'],
      [20, 'Stop and remove container: 1f_postgres'],
      [21, 'Cleaning up orphan processes'],
    ]
    const ran = [
      step(1, 'Set up job', 0),
      step(2, 'Initialize containers', 2),
      step(3, 'Test', 8),
      step(8, 'Stop containers', 20),
      step(9, 'Complete job', 21),
    ]
    expect(cut(services, ran)).toEqual([
      '1 Set up job: 0-1',
      '2 Initialize containers: 1-3',
      '3 Test: 3-4',
      '8 Stop containers: 4-5',
      '9 Complete job: 5-6',
    ])
  })

  it('starts a log without its beginning at the step that ran at its first line', () => {
    const tail: Row[] = [
      [7, 'ok   mitoshi/internal/diag'],
      [9, 'Post job cleanup.'],
      [10, 'Cleaning up orphan processes'],
    ]
    expect(cut(tail, steps, true)).toEqual([
      '4 Build vtc from this commit: 0-1',
      '9 Post actions/checkout@v7: 1-2',
      '10 Complete job: 2-3',
    ])
  })

  it('names the parts by their commands when the steps are not known', () => {
    expect(cut(rows, [])).toEqual([
      '- Set up job: 0-4',
      '- actions/checkout@v7: 4-10',
      '- go build ./cmd/vtc: 10-14',
      '- Clean up: 14-16',
      '- Complete job: 16-17',
    ])
  })
})
