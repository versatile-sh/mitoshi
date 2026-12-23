import { renderToStaticMarkup } from 'react-dom/server'
import { Provider } from 'react-redux'
import { describe, expect, it, vi } from 'vite-plus/test'
import { createStore } from '../../app/store'
import type { JobView } from '../../model/types'
import { JobsList, jobsMeta, type JobsListProps } from './JobsList'
import { job, view } from './testViews'

vi.mock('../../app/route', async (original) => ({
  ...(await original<typeof import('../../app/route')>()),
  usePlace: () => '/',
}))

vi.stubGlobal('location', { pathname: '/', search: '' })

const jobs = [
  job({ id: 1, name: 'lint', critical: true }),
  job({ id: 2, name: 'build', duration_s: 120 }),
  job({ id: 3, name: 'a-job-name-that-is-longer-than-its-column-can-hold-on-one-line' }),
]

const render = (all: JobView[], preview?: JobsListProps['preview']): string =>
  renderToStaticMarkup(
    <Provider store={createStore()}>
      <JobsList
        id="jobs"
        view={view(all)}
        drift={0}
        selected={null}
        onSelect={() => {}}
        {...(preview ? { preview } : {})}
      />
    </Provider>,
  )

const rowsOf = (html: string): string[] => html.match(/<button[^>]*job-row[^>]*>/g) ?? []

const hasRemark = (over: Parameters<typeof job>[0]): boolean =>
  rowsOf(render([job({ id: 1, name: 'build', ...over })])).some((row) => row.includes('aria-description='))

describe('JobsList', () => {
  describe('as the master list of the Jobs tab', () => {
    const html = render(jobs)

    it('takes what is left of the screen and scrolls inside', () => {
      expect(html).toContain('data-panel-size="fill"')
      expect(html).not.toContain('jobs-scroll')
    })

    it('says how many jobs there are and how long the run took in its head, once', () => {
      expect(jobsMeta(view(jobs, 'completed'), 200)).toBe('3 jobs · took 3m 20s')
      expect(html.match(/3 jobs/g)).toHaveLength(1)
    })

    it('writes the outcome of a job only when its icon does not tell it', () => {
      expect(html).not.toContain('job-outcome')
      expect(render([job({ id: 1, status: 'queued', conclusion: '' })])).not.toContain('job-outcome')
      expect(render([job({ id: 1, conclusion: 'cancelled' })])).toContain('>Cancelled</span>')
    })

    it('says critical path in words, not with a dot alone', () => {
      expect(html.match(/>critical path</g)).toHaveLength(1)
    })

    it('has one row per job and the header outside the list', () => {
      expect(rowsOf(html)).toHaveLength(3)
      expect(html).toContain('class="jobs-head"')
    })

    it('never names a job in a native title on the row, also when its name is cut', () => {
      for (const row of rowsOf(html)) expect(row).not.toContain('title=')
      expect(html).toContain('a-job-name-that-is-longer-than-its-column-can-hold-on-one-line</span>')
    })

    it('has a remark on a row only where it tells more than the row does', () => {
      expect(hasRemark({ critical: false })).toBe(false)
      expect(hasRemark({ critical: true })).toBe(true)
    })
  })

  describe('its head', () => {
    const v = view([
      job({ id: 1 }),
      job({ id: 2, conclusion: 'failure' }),
      job({ id: 3, status: 'in_progress' }),
    ])

    it('counts what ended and what failed while the run is going', () => {
      expect(jobsMeta(v, 65)).toBe('2 of 3 jobs done · 1 failed · running for 1m 05s')
    })

    it('has one job, not one jobs', () => {
      expect(jobsMeta(view([job({ id: 1 })]), 0)).toBe('1 job')
    })
  })

  describe('as a preview, on a Summary with no room for the list', () => {
    const failed = job({ id: 4, name: 'deploy', conclusion: 'failure' })
    const html = render([...jobs, failed], { rows: 2, to: '/jobs' })

    it('shows its first rows whole, a failed job before the others', () => {
      expect(html).toContain('data-panel-size="grow"')
      expect(rowsOf(html)).toHaveLength(2)
      expect(html.indexOf('deploy')).toBeLessThan(html.indexOf('lint'))
    })

    it('counts every job and links to the whole list', () => {
      expect(html).toContain('4 jobs · 1 failed')
      expect(html).toContain('href="/jobs"')
      expect(html).toContain('All 4')
    })

    it('has no link when every row is already there', () => {
      expect(render(jobs, { rows: 6, to: '/jobs' })).not.toContain('All 3')
    })
  })
})
