import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it, vi } from 'vite-plus/test'
import { ConfigProvider } from '../../app/config'
import type { Failure } from '../diagnosis/types'
import { workflowTree } from './derive'
import type { SilentHead } from './head'
import { PrChecks } from './PrChecks'
import { goingRun, listedRun, prCheck, prDetail, prSummary } from './testData'
import type { PrDetail } from './types'

const diagnosis = vi.hoisted(() => ({
  data: undefined as { failures: unknown[] } | undefined,
  isLoading: false,
}))

vi.mock('../diagnosis/api', () => ({ useDiagnosisQuery: () => diagnosis }))
vi.stubGlobal('location', { pathname: '/', search: '' })

const pr = prSummary()
const ci = listedRun(501, 'ci', { number: 1790, duration_s: 600 })
const runs = [ci, listedRun(502, 'lint', { number: 868 })]
const checks = [
  prCheck(91, 'test', { run_id: 501, job_id: 91 }),
  prCheck(92, 'race', { run_id: 501, job_id: 92 }),
  prCheck(93, 'vet', { run_id: 502, job_id: 93 }),
]

const page = (of: Partial<PrDetail>, silent: SilentHead | null, now: number) => {
  const detail = prDetail(of)
  return (
    <PrChecks
      nodes={workflowTree(detail)}
      checks={detail.checks}
      pr={pr}
      silent={silent}
      deltas={new Map()}
      room
      now={now}
    />
  )
}

const draw = (of: Partial<PrDetail>, silent: SilentHead | null = null): string =>
  renderToStaticMarkup(page(of, silent, Date.parse('2026-12-18T12:00:00Z')))

const drawAt = (at: string, of: Partial<PrDetail>): string => {
  const now = Date.parse(at)
  vi.useFakeTimers({ now })
  const out = renderToStaticMarkup(
    <ConfigProvider value={{ mode: 'server', repos: [] }}>{page(of, null, now)}</ConfigProvider>,
  )
  vi.useRealTimers()
  return out
}

const words = (html: string): string => html.replaceAll(/<[^>]*>/g, ' ').replaceAll(/\s+/g, ' ')

const failure = (job_id: number, title: string): Failure => ({
  id: title,
  job_id,
  kind: 'test',
  title,
  message: '',
  excerpt: ['--- FAIL: TestCart', 'want 3, got 4'],
  hint: '',
})

const failing = (names: string[]): Partial<PrDetail> => ({
  runs: [ci],
  checks: names.map((name, i) =>
    prCheck(i + 1, name, { run_id: 501, job_id: i + 1, conclusion: 'failure', required: i === 0 }),
  ),
})

describe('PrChecks', () => {
  describe('with the runs of the latest commit', () => {
    const out = draw({ runs, checks })

    it('names each workflow once, and its name opens its pipeline on this page', () => {
      expect(out).toContain('/pr/o/r/7?tab=pipeline&amp;run=501')
      expect(out).toContain('/pr/o/r/7?tab=pipeline&amp;run=502')
      expect(words(out)).toContain('ci 10m 00s #1790 2 jobs')
    })
    it('opens a job in the pipeline of this page, never elsewhere', () => {
      expect(out).toContain('/pr/o/r/7?tab=pipeline&amp;run=501&amp;job=91')
      expect(out).not.toContain('target="_blank"')
      expect(out).not.toMatch(/ href="\/run\//)
    })
    it('opens on the longest workflow when all is well and leaves the others closed', () => {
      expect(out.match(/class="fold-arrow" aria-expanded="true"/g)).toHaveLength(1)
      expect(out.match(/class="fold-arrow" aria-expanded="false"/g)).toHaveLength(1)
    })
  })

  describe('with failed jobs', () => {
    it('marks a required job that was cancelled, which blocks the merge too', () => {
      const stopped = { run_id: 501, conclusion: 'cancelled' } as const
      const out = draw({
        runs: [ci],
        checks: [
          prCheck(1, 'windows', { ...stopped, job_id: 1, required: true }),
          prCheck(2, 'advice', { ...stopped, job_id: 2, required: false }),
        ],
      })
      expect(words(out)).toMatch(/windows required /)
      expect(out.match(/>required</g)).toHaveLength(1)
    })
    it('shows once what broke two of them, under both, and marks the required one', () => {
      diagnosis.data = { failures: [failure(1, 'TestCart failed'), failure(2, 'TestCart failed')] }
      const out = draw(failing(['test (linux)', 'test (windows)']))
      expect(out.match(/want 3, got 4/g)).toHaveLength(1)
      expect(words(out)).toMatch(/test \(linux\) required .*test \(windows\) .*TestCart failed/)
      expect(out.match(/>required</g)).toHaveLength(1)
    })
    it('opens the log of a failed job', () => {
      expect(draw(failing(['test']))).toContain('run=501&amp;job=1&amp;pane=logs')
    })
    it('shows the log lines of the first three causes, and the names of the others', () => {
      const names = ['a', 'b', 'c', 'd']
      diagnosis.data = { failures: names.map((n, i) => failure(i + 1, `${n} broke`)) }
      const out = draw(failing(names))
      expect(out.match(/want 3, got 4/g)).toHaveLength(3)
      expect(out).toContain('d broke')
    })
    it('keeps the place of the reason while it is read', () => {
      diagnosis.data = undefined
      diagnosis.isLoading = true
      const out = draw(failing(['test']))
      diagnosis.isLoading = false
      expect(out).toContain('check-why is-waiting')
    })
  })

  describe('with jobs that passed beside jobs that need a look', () => {
    it('folds the passing ones behind one row that counts them', () => {
      diagnosis.data = undefined
      const out = draw({
        runs: [ci],
        checks: [
          ...checks.slice(0, 2),
          prCheck(94, 'e2e', { run_id: 501, job_id: 94, conclusion: 'failure' }),
        ],
      })
      expect(words(out)).toContain('2 passing jobs')
      expect(out).not.toContain('race')
    })
  })

  describe('with a run that goes on', () => {
    it('counts on the time of the run and of its job, and says none for a job that waits', () => {
      diagnosis.data = undefined
      const out = drawAt('2026-12-18T10:02:00Z', {
        runs: [goingRun(501, 'ci')],
        checks: [
          prCheck(91, 'build', { run_id: 501, status: 'in_progress', started_at: '2026-12-18T10:01:30Z' }),
          prCheck(92, 'deploy', {
            run_id: 501,
            status: 'queued',
            duration_s: 0,
            started_at: '2026-12-18T10:00:00Z',
          }),
        ],
      })
      expect(words(out)).toContain('ci 2m 00s')
      expect(words(out)).toMatch(/build .*30s .*deploy .*–/)
    })
  })

  describe('with checks of a run that this server does not follow', () => {
    it('still opens its pipeline and its jobs here', () => {
      const out = draw({ checks })
      expect(out).toContain('?tab=pipeline&amp;run=501')
      expect(out).toContain('?tab=pipeline&amp;run=501&amp;job=91')
      expect(out).not.toContain('target="_blank"')
    })
  })

  describe('with the check of another app', () => {
    it('counts it as a check and opens it where it lives', () => {
      const out = draw({
        checks: [prCheck(1, 'config', { app: 'Dependabot', url: 'https://github.com/o/r/runs/1' })],
      })
      expect(words(out)).toContain('Dependabot')
      expect(words(out)).toContain('1 check')
      expect(out).toContain('target="_blank"')
      expect(out).not.toContain('tab=pipeline')
    })
  })

  describe('without a run on the latest commit', () => {
    const reason = 'The branch conflicts with main.'

    it('says why and leads to the last run of the branch', () => {
      const out = draw({}, { reason, last: ci })
      expect(out).toContain('No CI run on the latest commit')
      expect(out).toContain('abc1234')
      expect(out).toContain(reason)
      expect(words(out)).toContain('Last run: ci #1790 succeeded on')
      expect(out).toMatch(/tab=pipeline&amp;run=501"[^>]*>ci #1790</)
    })
    it('names no run when the branch never had one', () => {
      const out = draw({}, { reason, last: null })
      expect(out).toContain(reason)
      expect(out).not.toContain('tab=pipeline')
    })
    it('waits for the last run without saying there is none', () => {
      expect(draw({}, { reason, last: undefined })).toContain('skeleton')
    })
  })

  describe('with a run that did not start', () => {
    it('names it and still opens it', () => {
      const out = draw({ runs: [listedRun(503, 'release', { conclusion: 'startup_failure' })] })
      expect(out).toContain('did not start')
      expect(out).toContain('?tab=pipeline&amp;run=503')
      expect(words(out)).toContain('no job ran')
    })
  })
})
