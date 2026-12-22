import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vite-plus/test'
import { workflowTree } from './derive'
import type { SilentHead } from './head'
import { PrWorkflows } from './PrWorkflows'
import { listedRun, prCheck, prDetail, prSummary } from './testData'
import type { PrDetail } from './types'

const pr = prSummary()
const ci = listedRun(501, 'ci', { number: 1790 })
const runs = [ci, listedRun(502, 'lint', { number: 868 })]
const checks = [
  prCheck(91, 'test', { run_id: 501, job_id: 91 }),
  prCheck(92, 'race', { run_id: 501, job_id: 92 }),
  prCheck(93, 'vet', { run_id: 502, job_id: 93 }),
]
const now = Date.parse('2026-12-18T12:00:00Z')

const draw = (of: Partial<PrDetail>, silent: SilentHead | null = null): string =>
  renderToStaticMarkup(<PrWorkflows nodes={workflowTree(prDetail(of))} pr={pr} now={now} silent={silent} />)

describe('PrWorkflows', () => {
  describe('with the runs of the latest commit', () => {
    const out = draw({ runs, checks })

    it('offers the pipeline of each run', () => {
      expect(out).toContain('aria-label="Open pipeline of ci"')
      expect(out).toContain('#/pr/o/r/7?tab=pipeline&amp;run=501')
      expect(out).toContain('#/pr/o/r/7?tab=pipeline&amp;run=502')
    })
    it('opens each job here, with a mark that says it can be opened', () => {
      expect(out).toContain('#/run/o/r/501/1?tab=graph&amp;job=91')
      expect(out).not.toContain('target="_blank"')
      expect(out.match(/pr-job-go/g)).toHaveLength(out.match(/pr-job-name/g)?.length ?? 0)
    })
  })

  describe('with checks of a run that this server does not follow', () => {
    it('still opens its pipeline and its jobs here', () => {
      const out = draw({ checks })
      expect(out).toContain('?tab=pipeline&amp;run=501')
      expect(out).toContain('#/run/o/r/501/0?tab=graph&amp;job=91')
      expect(out).not.toContain('target="_blank"')
    })
  })

  describe('with the check of another app', () => {
    it('counts it as a check and opens it where it lives', () => {
      const out = draw({
        checks: [prCheck(1, 'config', { app: 'Dependabot', url: 'https://github.com/o/r/runs/1' })],
      })
      expect(out).toContain('1/1 checks')
      expect(out).toContain('target="_blank"')
      expect(out).not.toContain('Open pipeline')
    })
  })

  describe('without a run on the latest commit', () => {
    const reason = 'The branch conflicts with main.'

    it('says why and opens the last run of the branch', () => {
      const out = draw({}, { reason, last: ci })
      expect(out).toContain('No CI run on the latest commit')
      expect(out).toContain('abc1234')
      expect(out).toContain(reason)
      expect(out).toContain('Last run: ci #1790 succeeded on')
      expect(out).toContain('Open last pipeline')
    })
    it('offers no button when the branch never had a run', () => {
      const out = draw({}, { reason, last: null })
      expect(out).toContain(reason)
      expect(out).not.toContain('Open last pipeline')
    })
    it('waits for the last run without saying there is none', () => {
      expect(draw({}, { reason, last: undefined })).toContain('skeleton')
    })
  })

  describe('with a run that did not start', () => {
    it('names it and still opens it', () => {
      const out = draw({ runs: [listedRun(503, 'release', { conclusion: 'startup_failure' })] })
      expect(out).toContain('did not start')
      expect(out).toContain('Open pipeline')
      expect(out).not.toContain('0/0')
    })
  })
})
