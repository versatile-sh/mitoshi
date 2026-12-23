import { describe, expect, it } from 'vite-plus/test'
import type { JobView, StepView } from '../../model/types'
import { job } from '../run/testViews'
import {
  excerptOf,
  failureAt,
  isRoot,
  jobNames,
  jobsOf,
  kindOfFailure,
  messageOf,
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

describe('isRoot', () => {
  it('is what no earlier failure explains; a gate never is', () => {
    expect(isRoot(fail('a'))).toBe(true)
    expect(isRoot(fail('a', { upstream: [] }))).toBe(true)
    expect(isRoot(fail('a', { upstream: ['b'] }))).toBe(false)
    expect(isRoot(fail('a', { kind: 'gate' }))).toBe(false)
  })
})

describe('problemsOf', () => {
  it('keeps the order of the server, which starts at the root', () => {
    const list = [fail('b', { kind: 'unknown' }), fail('a', { kind: 'build', upstream: ['b'] })]
    expect(idsOf(problemsOf(list, [failed(1)]))).toEqual(['b', 'a'])
  })

  it('sets a failed job without a diagnosis before cancelled jobs and what came later', () => {
    const list = [
      fail('root'),
      fail('cancelled', { kind: 'cancelled' }),
      fail('later', { upstream: ['root'] }),
      fail('gate', { kind: 'gate' }),
    ]
    expect(idsOf(problemsOf(list, [failed(1), failed(9)]))).toEqual([
      'root',
      'job-9',
      'cancelled',
      'later',
      'gate',
    ])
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
  it('marks the line that holds the message, not the exit code after it', () => {
    const message = 'x.sh: line 1: vtc: No such file or directory'
    const f = fail('a', {
      message,
      excerpt: ['vtc plan', message, '##[error]Process completed with exit code 127.'],
    })
    expect(excerptOf(f)).toEqual({
      lines: ['vtc plan', message, 'Process completed with exit code 127.'],
      focus: 1,
    })
  })
  it('is empty without lines, or when its only line is the message', () => {
    expect(excerptOf(fail('a'), 12)).toEqual({ lines: [], focus: -1 })
    const message = 'The job has exceeded the maximum execution time of 20m0s'
    expect(excerptOf(fail('a', { message, excerpt: [`##[error]${message}`] })).lines).toEqual([])
  })
})

describe('messageOf', () => {
  const f = fail('a', { message: 'got 3, want 2' })
  it('is empty when a log line under it says the same', () => {
    expect(messageOf(f, ['=== RUN', '    sum_test.go:9: got 3, want 2'])).toBe('')
  })
  it('is the message when no line says it', () => {
    expect(messageOf(f, ['=== RUN'])).toBe('got 3, want 2')
    expect(messageOf(f, [])).toBe('got 3, want 2')
  })
})
