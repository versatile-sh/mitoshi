import { describe, expect, it } from 'vite-plus/test'
import { href } from '../../app/route'
import type { Finding, RunView } from '../../model/types'
import type { Failure } from '../diagnosis/types'
import { fixesOf } from './fixes'
import type { RunRoute } from './tabs'
import { finding, job, view } from './testViews'

const route: RunRoute = { name: 'run', repo: 'o/r', id: 1, attempt: 1 }

const failure = (id: string, over: Partial<Failure> = {}): Failure => ({
  id,
  job_id: 7,
  kind: 'test',
  title: `${id} failed`,
  message: 'expected 1, received 2',
  hint: 'Read the excerpt first.',
  excerpt: null,
  ...over,
})

const run = (findings: Finding[] = [], over: Partial<RunView['run']> = {}): RunView => {
  const v = view([job({ id: 7, name: 'browser' })], 'completed')
  return { ...v, run: { ...v.run, ...over }, analysis: { ...v.analysis, findings } }
}

const names = (v: RunView, failures: Failure[] = []): string[] =>
  fixesOf(v, failures, route).list.map((f) => f.id)

const quiet = (id: string): Finding => finding({ id, severity: 'info' })

describe('what to fix in a run', () => {
  describe('when something broke it', () => {
    it('starts with the failures, whatever the findings weigh', () => {
      expect(
        names(run([finding({ id: 'slow', severity: 'critical' })]), [failure('a'), failure('b')]),
      ).toEqual(['a', 'b', 'slow'])
    })

    it('says a failure once: the finding that repeats it is left out', () => {
      const twin = finding({ id: 'twin', action: { kind: 'fix', text: '', params: { failure_id: 'a' } } })
      expect(names(run([twin]), [failure('a')])).toEqual(['a'])
      expect(names(run([twin]), [])).toEqual(['twin'])
    })

    it('shows a failure that only the analysis could read in the place of its job without a cause', () => {
      const known = finding({
        id: 'known',
        job_id: 7,
        action: { kind: 'fix', text: '', params: { failure_id: 'x' } },
      })
      const { list } = fixesOf(
        run([finding({ id: 'slow' }), known]),
        [failure('job-7'), failure('job-8', { job_id: 8 })],
        route,
      )
      expect(list.map((f) => [f.id, f.mark])).toEqual([
        ['known', 'failed'],
        ['job-8', 'failed'],
        ['slow', 'high'],
      ])
    })

    it('counts a failure that only followed another one', () => {
      const gate = failure('gate', { kind: 'gate', upstream: ['a'] })
      const later = failure('later', { upstream: ['a'] })
      expect(names(run(), [failure('a'), gate])).toEqual(['a'])
      expect(fixesOf(run(), [failure('a'), gate], route).rest).toBe(
        '1 more failure only followed from this one.',
      )
      expect(fixesOf(run(), [failure('a'), failure('b'), gate, later], route).rest).toBe(
        '2 more failures only followed from these.',
      )
    })

    it('leaves what it has no room for to the tab with all failures', () => {
      const many = Array.from({ length: 7 }, (_, i) => failure(`f${i}`))
      const { list, rest } = fixesOf(run(), many, route)
      expect(list).toHaveLength(5)
      expect(rest).toBe('2 more failures in the tab Failures.')
    })

    it('opens the failure in its tab, and says where it was and what to do', () => {
      const [fix] = fixesOf(run(), [failure('a', { file: 'a.spec.ts', line: 4 })], route).list
      expect(fix && href(fix.to)).toMatch(/tab=failures.*job=7.*open=a|tab=failures.*open=a.*job=7/)
      expect(fix).toMatchObject({
        text: 'expected 1, received 2',
        place: 'browser · a.spec.ts:4',
        next: 'Read its log first.',
      })
    })
  })

  describe('when a run did not start', () => {
    it('says so, although no job failed', () => {
      const [fix] = fixesOf(run([], { conclusion: 'startup_failure' }), [], route).list
      expect(fix?.title).toBe('This run did not start')
    })
  })

  describe('when a job was only cancelled', () => {
    it('is no failure', () => {
      expect(names(run(), [failure('stopped', { kind: 'cancelled' })])).toEqual([])
    })
  })

  describe('when nothing broke', () => {
    it('has the findings that ask for a change, the worst first, and counts those that do not', () => {
      const saves = finding({ id: 'saves', severity: 'info', savings: { seconds: 60, usd: null } })
      const findings = [quiet('q1'), saves, finding({ id: 'low', severity: 'low' }), finding({ id: 'high' })]
      const { list, rest } = fixesOf(run(findings), [], route)
      expect(list.map((f) => f.id)).toEqual(['high', 'low', 'saves'])
      expect(rest).toBe('1 more insight describes the run and asks for no fix.')
      expect(fixesOf(run([quiet('q1'), quiet('q2')]), [], route).rest).toBe(
        '2 more insights describe the run and ask for no fix.',
      )
    })

    it('says what happened and what to do in the words of the check', () => {
      const waited = finding({
        id: 'queue',
        detector: 'PAR006',
        title: '14 jobs waited for a free machine',
        happened: 'They waited 1h 12m in all, one of them 8m 29s.',
        action: { kind: 'add', text: 'Add machines, or start fewer jobs at once.' },
      })
      expect(fixesOf(run([waited]), [], route).list[0]).toMatchObject({
        title: '14 jobs waited for a free machine',
        text: 'They waited 1h 12m in all, one of them 8m 29s.',
        next: 'Add machines, or start fewer jobs at once.',
      })
    })

    it('opens a finding in the tab Insights', () => {
      const [fix] = fixesOf(run([finding({ id: 'F9' })]), [], route).list
      expect(fix && href(fix.to)).toMatch(/tab=insights.*open=F9/)
    })
  })
})
