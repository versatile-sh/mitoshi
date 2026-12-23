import { renderToStaticMarkup } from 'react-dom/server'
import { Provider } from 'react-redux'
import { describe, expect, it, vi } from 'vite-plus/test'
import { createStore } from '../../app/store'
import type { Footprint, JobView, StepView } from '../../model/types'
import { diagnosisApi } from '../diagnosis/api'
import type { Failure } from '../diagnosis/types'
import { JobDetail } from './JobDetail'
import type { RunRoute } from './tabs'
import { job, view } from './testViews'

vi.mock('../../app/route', async (original) => ({
  ...(await original<typeof import('../../app/route')>()),
  usePlace: () => '/',
}))

vi.stubGlobal('location', { pathname: '/', search: '' })

const footprint: Footprint = {
  samples: 30,
  cpu_avg: 61,
  cpu_p95: 90,
  mem_peak: 2_147_483_648,
  mem_peak_pct: 40,
  iowait_avg: 1,
  psi_cpu_max: 0,
  psi_mem_max: 0,
  psi_io_max: 0,
}

const step = (number: number, name: string, over: Partial<StepView> = {}): StepView => ({
  number,
  name,
  status: 'completed',
  conclusion: 'success',
  duration_s: 2,
  pct_of_job: 20,
  kind: 'other',
  ...over,
})

const failure: Failure = {
  id: 'f',
  job_id: 5,
  kind: 'test',
  title: 'testPlan panics',
  message: '',
  excerpt: null,
  hint: '',
  step_number: 1,
  log_line: 56,
}

const run: RunRoute = { name: 'run', repo: 'o/r', id: 1, attempt: 0, tab: 'jobs' }

type Setup = {
  over?: Partial<JobView>
  route?: Partial<RunRoute>
  closes?: boolean
  failures?: Failure[]
  provider?: string
}

const render = ({
  over = {},
  route = {},
  closes = false,
  failures = [],
  provider = 'github',
}: Setup = {}): string => {
  const j = job({ id: 5, name: 'lighthouse-site', started_at: '2026-12-18T00:00:05Z', ...over })
  const v = view([j])
  const store = createStore()
  store.dispatch(
    diagnosisApi.util.upsertQueryEntries([
      {
        endpointName: 'diagnosis',
        arg: { repo: 'o/r', id: 1, attempt: 1 },
        value: { failures, annotations: [], delivery: [] },
      },
    ]),
  )
  return renderToStaticMarkup(
    <Provider store={store}>
      <JobDetail
        view={{ ...v, run: { ...v.run, provider } }}
        job={j}
        drift={0}
        mode="server"
        route={{ ...run, ...route }}
        picked
        closes={closes}
        onPane={() => {}}
        onClose={() => {}}
      />
    </Provider>,
  )
}

const optionsOf = (html: string): string[] =>
  [...html.matchAll(/<label class="segmented-item[^"]*">.*?<span>(.*?)<\/span>/g)].map((m) => m[1] ?? '')

const ALL = ['Steps', 'Log', 'Findings', 'Tests']

describe('JobDetail', () => {
  describe('its views', () => {
    it('are the steps, the log, the findings and the tests', () => {
      expect(optionsOf(render())).toEqual(ALL)
    })

    it('have no log where the provider hands none out', () => {
      expect(optionsOf(render({ provider: 'gitlab' }))).toEqual(['Steps', 'Findings', 'Tests'])
    })

    it('have no log when the job was skipped, also where the address asks for it', () => {
      const html = render({ over: { conclusion: 'skipped' }, route: { job: 5, pane: 'logs' } })
      expect(optionsOf(html)).toEqual(['Steps', 'Findings', 'Tests'])
      expect(html).toContain('This job was skipped')
    })

    it('keep the log of a job that waits for a runner, because it comes', () => {
      expect(optionsOf(render({ over: { status: 'queued', started_at: null } }))).toEqual(ALL)
    })

    it('are the same beside the timeline, with a button that closes the panel', () => {
      const html = render({ closes: true, route: { tab: 'graph', job: 5 } })
      expect(optionsOf(html)).toEqual(ALL)
      expect(html).toContain('aria-label="Close lighthouse-site"')
      expect(render()).not.toContain('aria-label="Close lighthouse-site"')
    })
  })

  describe('the steps', () => {
    const steps = [
      step(1, 'Set up job'),
      step(2, 'Run actions/checkout@0c366fd6a839edf440554fa01a7085ccba70ac98'),
      step(3, 'Only on Windows', { conclusion: 'skipped', duration_s: 0, pct_of_job: 0 }),
    ]
    const html = render({ over: { step_views: steps } })
    const rows = html.match(/<(button|div)[^>]*class="job-row[^>]*>/g) ?? []

    it('are buttons that open the log of the step', () => {
      expect(rows.filter((r) => r.startsWith('<button'))).toHaveLength(2)
      expect(html).toContain('actions/checkout@0c366fd')
    })

    it('cannot be opened when they were skipped, because such a step has no log', () => {
      expect(rows.filter((r) => r.startsWith('<div'))).toHaveLength(1)
      expect(html).toContain('>skipped<')
    })
  })

  describe('a failed job', () => {
    it('says why above its figures and leads to the line in the log', () => {
      const html = render({
        over: { conclusion: 'failure', step_views: [step(1, 'Unit tests')] },
        failures: [failure],
      })
      expect(html.indexOf('testPlan panics')).toBeGreaterThan(0)
      expect(html.indexOf('testPlan panics')).toBeLessThan(html.indexOf('job-facts'))
      expect(html).toContain('Unit tests, log line 56')
      expect(html).toMatch(/tab=failures&amp;job=5&amp;open=f"[^>]*>Open in Failures/)
    })

    it('says so too in the other jobs that failed the same way, without a line of a log that is not theirs', () => {
      const html = render({
        over: { conclusion: 'failure', step_views: [step(1, 'Unit tests')] },
        failures: [{ ...failure, job_id: 4, job_ids: [4, 5] }],
      })
      expect(html).toContain('testPlan panics')
      expect(html).toContain('Unit tests</span>')
      expect(html).not.toContain('log line 56')
    })

    it('counts the failures it does not list', () => {
      const many = Array.from({ length: 6 }, (_, i) => ({ ...failure, id: `f${i}`, title: `case ${i}` }))
      expect(render({ over: { conclusion: 'failure' }, failures: many })).toContain('2 more failures. ')
    })
  })

  describe('on a job the sampler did not measure', () => {
    const html = render({ over: { step_views: [step(1, 'Set up job')] } })

    it('says so once, under the steps, with a link to the sampler docs', () => {
      expect(html).toContain('CPU and memory are not measured for this job')
      expect(html).toContain('href="https://github.com/versatile-sh/mitoshi/blob/main/action/README.md"')
      expect(html.indexOf('not measured')).toBeGreaterThan(html.indexOf('Set up job'))
      expect(html).not.toContain('Memory peak')
    })

    it('keeps how long it took and how long it waited', () => {
      expect(html).toContain('<dt>Duration</dt>')
      expect(html).toContain('In queue')
    })
  })

  describe('on a job the sampler measured', () => {
    const html = render({ over: { footprint } })

    it('shows CPU and memory and no sampler note', () => {
      expect(html).toContain('p95 90%')
      expect(html).toContain('<dt>Memory peak</dt>')
      expect(html).not.toContain('not measured for this job')
    })

    it('says what the disk moved in the same figure as its wait', () => {
      const read = { read_bytes: 3_865_470_566, write_bytes: 1_073_741_824 }
      const moved = render({ over: { footprint: { ...footprint, ...read } } })
      expect(moved).toMatch(/Disk wait<.*1\.0%<span class="muted"> 3\.6 GB read, 1\.0 GB written</)
      expect(html).not.toContain(' read, ')
    })
  })

  describe('its runner', () => {
    const labels = ['ubuntu-latest']
    const html = render({ over: { labels, runner_name: 'GitHub Actions 1000046125' } })

    it('stands with the figures in the words of the workflow, with the machine in a tooltip', () => {
      expect(html).toContain('>ubuntu-latest</dd>')
      expect(html).toContain('aria-description="The machine: GitHub Actions 1000046125"')
    })

    it('takes no room from the name in the head', () => {
      expect(html).not.toContain('cell-meta')
      expect(render({ over: { labels } })).not.toContain('The machine')
    })
  })

  it('says why a skipped job has no steps', () => {
    const html = render({ over: { conclusion: 'skipped' } })
    expect(html).toContain('This job was skipped')
    expect(html).not.toContain('job-facts')
  })

  it('shows the view the address names', () => {
    const html = render({ route: { job: 5, pane: 'findings' } })
    expect(html).toContain('Nothing to fix in this job')
    expect(html).not.toContain('job-facts')
  })
})
