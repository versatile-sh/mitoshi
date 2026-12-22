import { describe, expect, it } from 'vite-plus/test'
import type { JobView, StepView } from '../../model/types'
import { job } from '../run/testViews'
import {
  excerptOf,
  failureAt,
  jobNames,
  jobsOf,
  kindOfFailure,
  problemsOf,
  splitQuarantined,
  stepOf,
} from './derive'
import type { Failure } from './types'

const fail = (id: string, over: Partial<Failure> = {}): Failure => ({
  id,
  job_id: 1,
  kind: 'test',
  title: id,
  message: '',
  excerpt: null,
  hint: '',
  ...over,
})

const step = (number: number, name: string, conclusion: 'success' | 'failure'): StepView => ({
  number,
  name,
  status: 'completed',
  conclusion,
  duration_s: 1,
  pct_of_job: 50,
  kind: 'other',
})

const failed = (id: number, over: Partial<JobView> = {}): JobView =>
  job({ id, name: `job-${id}`, conclusion: 'failure', ...over })

const idsOf = (list: readonly Failure[]): string[] => list.map((f) => f.id)

describe('splitQuarantined', () => {
  describe('with quarantined and ordinary failures', () => {
    it('keeps the ordinary ones as active and lists the others apart', () => {
      const r = splitQuarantined([fail('a'), fail('b', { quarantined: true }), fail('c')])
      expect(idsOf(r.active)).toEqual(['a', 'c'])
      expect(idsOf(r.quarantined)).toEqual(['b'])
    })
  })

  describe('without failures', () => {
    it('returns two empty lists', () => {
      expect(splitQuarantined([])).toEqual({ active: [], quarantined: [] })
    })
  })
})

describe('problemsOf', () => {
  it('starts with what broke by itself: flaky tests, cancelled jobs and gates come after it', () => {
    const list = problemsOf(
      [
        fail('gate', { kind: 'gate' }),
        fail('cancelled', { kind: 'cancelled' }),
        fail('flaky', { flaky: true }),
        fail('lint', { kind: 'lint' }),
      ],
      [failed(1)],
    )
    expect(idsOf(list)).toEqual(['lint', 'flaky', 'cancelled', 'gate'])
  })

  it('lets a failed job that nothing explains stand for itself, with the step that failed', () => {
    const jobs = [
      failed(1),
      failed(2, { step_views: [step(1, 'Set up', 'success'), step(2, 'Run make test', 'failure')] }),
      failed(3),
      job({ id: 4, conclusion: 'success' }),
    ]
    const list = problemsOf([fail('a', { job_ids: [1, 3] })], jobs)
    expect(idsOf(list)).toEqual(['a', 'job-2'])
    expect(list[1]).toMatchObject({ job_id: 2, step_number: 2, title: 'Step "make test" failed' })
  })
})

describe('failureAt', () => {
  const list = [
    fail('a', { job_id: 1, step_number: 2, log_line: 10 }),
    fail('b', { job_id: 1, step_number: 3, log_line: 90 }),
    fail('c', { job_id: 2, job_ids: [2, 7] }),
  ]
  it('takes the failure the address names, whatever job it carries', () => {
    expect(failureAt(list, { open: ['c'], job: 1 })?.id).toBe('c')
  })
  it('takes the one at the place in the log, else the first of the job', () => {
    expect(failureAt(list, { job: 1, line: 90 })?.id).toBe('b')
    expect(failureAt(list, { job: 1, step: 3, line: 4 })?.id).toBe('b')
    expect(failureAt(list, { job: 1 })?.id).toBe('a')
    expect(failureAt(list, { job: 7 })?.id).toBe('c')
  })
  it('takes none for a job without a failure or for no job', () => {
    expect(failureAt(list, { job: 5 })).toBeUndefined()
    expect(failureAt(list, {})).toBeUndefined()
    expect(failureAt(list, { open: ['gone'] })).toBeUndefined()
  })
})

describe('the words of a failure', () => {
  it('names the kind and the tool only when they add something to the title', () => {
    expect(kindOfFailure(fail('a', { tool: 'go test' }))).toBe('Test, go test')
    expect(kindOfFailure(fail('a', { kind: 'infra', tool: 'runner' }))).toBe('Runner')
    expect(kindOfFailure(fail('a', { kind: 'cancelled' }))).toBe('')
    expect(kindOfFailure(fail('a', { kind: 'unknown' }))).toBe('')
  })
  it('names up to two jobs and counts the rest', () => {
    const jobs = [failed(1), failed(2), failed(3)]
    expect(jobNames(fail('a', { job_ids: [1, 2] }), jobs)).toBe('job-1, job-2')
    expect(jobNames(fail('a', { job_ids: [1, 2, 3] }), jobs)).toBe('job-1 and 2 more jobs')
    expect(jobsOf(fail('a', { job_id: 2, job_ids: [1, 2] }))).toEqual([2, 1])
  })
  it('names the step unless the title does', () => {
    const jobs = [failed(1, { step_views: [step(4, 'Run unit tests', 'failure')] })]
    expect(stepOf(fail('a', { step_number: 4 }), jobs)).toBe('unit tests')
    expect(stepOf(fail('a', { step_number: 4, title: 'Step "unit tests" failed' }), jobs)).toBe('')
    expect(stepOf(fail('a'), jobs)).toBe('')
  })
})

describe('excerptOf', () => {
  it('drops the marks of the runner and the lines that held nothing else', () => {
    const f = fail('a', { excerpt: ['##[group]Run make', 'make', '##[endgroup]', '##[error]exit code 1'] })
    expect(excerptOf(f, 12)).toEqual({ lines: ['Run make', 'make', 'exit code 1'], focus: 2 })
  })
  it('keeps the most telling lines of a long one: from just before the first that says it failed', () => {
    const before = Array.from({ length: 9 }, (_, i) => `ok ${i}`)
    const after = Array.from({ length: 20 }, (_, i) => `at ${i}`)
    const f = fail('a', {
      file: 'x.go',
      line: 3,
      excerpt: [...before, '--- FAIL: TestX', ...after, 'x.go:3'],
    })
    const { lines, focus } = excerptOf(f, 6)
    expect(lines).toEqual(['ok 6', 'ok 7', 'ok 8', '--- FAIL: TestX', 'at 0', 'at 1'])
    expect(focus).toBe(3)
  })
  it('marks the line of the file when no line says it failed', () => {
    const f = fail('a', { file: 'pkg/main.go', line: 7, excerpt: ['main.go:7:2: assignment has no effect'] })
    expect(excerptOf(f, 12).focus).toBe(0)
  })
  it('is empty without lines', () => {
    expect(excerptOf(fail('a'), 12)).toEqual({ lines: [], focus: -1 })
  })
})
