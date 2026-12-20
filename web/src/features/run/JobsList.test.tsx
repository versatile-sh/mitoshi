import { renderToStaticMarkup } from 'react-dom/server'
import { Provider } from 'react-redux'
import { describe, expect, it, vi } from 'vite-plus/test'
import { createStore } from '../../app/store'
import { JobsList } from './JobsList'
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

const render = (compact: boolean): string =>
  renderToStaticMarkup(
    <Provider store={createStore()}>
      <JobsList id="jobs" view={view(jobs)} drift={0} selected={null} onSelect={() => {}} compact={compact} />
    </Provider>,
  )

describe('JobsList', () => {
  describe('compact, as on the Summary', () => {
    const html = render(true)

    it('is a small panel whose body is exactly the list height', () => {
      expect(html).toContain('data-panel-size="s"')
      expect(html).toContain('cell-body-list')
    })

    it('names completion coverage and elapsed scope before the rows', () => {
      expect(html).toContain('3 of 3 jobs finished')
      expect(html).toContain('wall time')
      expect(html).toContain('Duration')
      expect(html).toContain('Completed</span>')
    })

    it('has one row per job and the header outside the list', () => {
      expect(html.match(/class="job-row/g)).toHaveLength(3)
      expect(html).toContain('class="jobs-head"')
    })

    it('has no scroller of its own: the panel body is the one scroller', () => {
      expect(html).not.toContain('jobs-scroll')
    })

    it('names a cut job in the kit tooltip, never in a native title on the row', () => {
      const rows = html.match(/<button[^>]*job-row[^>]*>/g) ?? []
      expect(rows).toHaveLength(3)
      for (const row of rows) {
        expect(row).not.toContain('title=')
        expect(row).toContain('aria-describedby=')
      }
      expect(html).toContain('a-job-name-that-is-longer-than-its-column-can-hold-on-one-line</span>')
    })
  })

  describe('as the master list of the Jobs tab', () => {
    const html = render(false)

    it('takes the default panel size and no minimum height', () => {
      expect(html).toContain('data-panel-size="l"')
      expect(html).not.toContain('cell-body-list')
    })
  })
})
