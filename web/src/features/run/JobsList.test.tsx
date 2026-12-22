import { renderToStaticMarkup } from 'react-dom/server'
import { Provider } from 'react-redux'
import { describe, expect, it, vi } from 'vite-plus/test'
import { createStore } from '../../app/store'
import type { JobView } from '../../model/types'
import { JobsList, type JobsListProps } from './JobsList'
import { job, view } from './testViews'

vi.mock('../../app/route', async (original) => ({
  ...(await original<typeof import('../../app/route')>()),
  useHash: () => '',
}))

vi.stubGlobal('location', { hash: '' })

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

describe('JobsList', () => {
  describe('as the master list of the Jobs tab', () => {
    const html = render(jobs)

    it('takes what is left of the screen and scrolls inside', () => {
      expect(html).toContain('data-panel-size="fill"')
      expect(html).not.toContain('jobs-scroll')
    })

    it('names completion coverage and elapsed scope before the rows', () => {
      expect(html).toContain('3 of 3 jobs finished')
      expect(html).toContain('wall time')
      expect(html).toContain('Duration')
      expect(html).toContain('Completed</span>')
    })

    it('has one row per job and the header outside the list', () => {
      expect(rowsOf(html)).toHaveLength(3)
      expect(html).toContain('class="jobs-head"')
    })

    it('names a cut job in the kit tooltip, never in a native title on the row', () => {
      for (const row of rowsOf(html)) {
        expect(row).not.toContain('title=')
        expect(row).toContain('aria-describedby=')
      }
      expect(html).toContain('a-job-name-that-is-longer-than-its-column-can-hold-on-one-line</span>')
    })
  })

  describe('as a preview, on a Summary with no room for the list', () => {
    const failed = job({ id: 4, name: 'deploy', conclusion: 'failure' })
    const html = render([...jobs, failed], { rows: 2, to: '#/jobs' })

    it('shows its first rows whole, a failed job before the others', () => {
      expect(html).toContain('data-panel-size="grow"')
      expect(rowsOf(html)).toHaveLength(2)
      expect(html.indexOf('deploy')).toBeLessThan(html.indexOf('lint'))
    })

    it('counts every job and links to the whole list', () => {
      expect(html).toContain('4 of 4 jobs finished')
      expect(html).toContain('href="#/jobs"')
      expect(html).toContain('All 4')
    })

    it('has no link when every row is already there', () => {
      expect(render(jobs, { rows: 6, to: '#/jobs' })).not.toContain('All 3')
    })
  })
})
