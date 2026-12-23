import { renderToStaticMarkup } from 'react-dom/server'
import { Provider } from 'react-redux'
import { describe, expect, it, vi } from 'vite-plus/test'
import { createStore } from '../../app/store'
import { duration } from '../../lib/format'
import type { JobView, RunView } from '../../model/types'
import { JobsList, jobsMeta } from './JobsList'
import { job, view } from './testViews'

vi.mock('../../app/route', async (original) => ({
  ...(await original<typeof import('../../app/route')>()),
  usePlace: () => '/run/o/r/1/1?tab=jobs&open=race',
}))

vi.stubGlobal('location', { pathname: '/', search: '' })

const jobs = [
  job({ id: 1, name: 'lint', critical: true }),
  job({ id: 2, name: 'build', duration_s: 120 }),
  job({ id: 3, name: 'a-job-name-that-is-longer-than-its-column-can-hold-on-one-line' }),
]

const shown = (run: RunView): string =>
  renderToStaticMarkup(
    <Provider store={createStore()}>
      <JobsList id="jobs" view={run} attempts={[]} drift={0} selected={null} onSelect={() => {}} />
    </Provider>,
  )

const render = (all: JobView[]): string => shown(view(all))

const rowsOf = (html: string): string[] => html.match(/<button[^>]*job-row[^>]*>/g) ?? []

const words = (html: string): string =>
  html
    .replace(/<[^>]*>/g, ' ')
    .replace(/[ \n]+/g, ' ')
    .trim()

const hasRemark = (over: Parameters<typeof job>[0]): boolean =>
  rowsOf(render([job({ id: 1, name: 'build', ...over })])).some((row) => row.includes('aria-description='))

describe('JobsList', () => {
  describe('as the master list of the Jobs tab', () => {
    const html = render(jobs)

    it('takes what is left of the screen and scrolls inside', () => {
      expect(html).toContain('data-panel-size="fill"')
      expect(html).not.toContain('jobs-scroll')
    })

    it('says how long the run took in its head, and not how many jobs the tab counts', () => {
      expect(jobsMeta(view(jobs, 'completed'), 200)).toBe('took 3m 20s')
      expect(html).not.toContain('3 jobs')
    })

    it('writes the outcome of a job only when its icon does not tell it', () => {
      expect(html).not.toContain('job-outcome')
      expect(render([job({ id: 1, status: 'queued', conclusion: '' })])).not.toContain('job-outcome')
      expect(render([job({ id: 1, conclusion: 'cancelled' })])).toContain('>Cancelled</span>')
    })

    it('says longest path in words, not with a dot alone', () => {
      expect(html.match(/>longest path</g)).toHaveLength(1)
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

  describe('with a job that runs several times', () => {
    const three = [1, 2, 3].map((index) => job({ id: index, name: `race (${index})`, group: 'race', index }))
    const split = (balanced: boolean): RunView => {
      const run = view(three)
      const [set] = run.shards ?? []
      return { ...run, shards: set ? [{ ...set, balanced, ratio: 2.16 }] : [] }
    }

    it('has one row for all of them, with their number, and one for each when it is open', () => {
      const html = shown(split(true))
      expect(html).toMatch(/is-group" aria-expanded="true">.*>race<.*count-pill mono">3</)
      expect(html.match(/job-label clip">[^<]*/g)?.map((s) => s.split('>')[1])).toEqual([
        'part 1',
        'part 2',
        'part 3',
      ])
    })

    it('says when a job is split unevenly, and how much longer its slowest part ran', () => {
      expect(shown(split(false))).toContain('>Uneven split<')
      expect(shown(split(false))).toContain(
        'Split into 3 parts. The time is that of the slowest one. It ran 2.2 times as long as the average one: see Split jobs.',
      )
      expect(shown(split(true))).not.toContain('Uneven split')
      expect(shown(split(true))).toContain('Split into 3 parts. The time is that of the slowest one."')
    })

    it('does not call it split when each of them ran with other settings', () => {
      const html = shown({ ...view(three), shards: [] })
      expect(html).toContain('This job runs 3 times, each time with other settings (a matrix).')
      expect(html).not.toContain('part 1')
      expect(html.match(/job-label clip">[^<]*/g)?.map((s) => s.split('>')[1])).toEqual(['1', '2', '3'])
    })
  })

  describe('of an attempt that ran only some jobs again', () => {
    const old: Partial<JobView> = {
      kept: true,
      conclusion: 'success',
      duration_s: 0,
      started_at: '2026-12-22T02:08:59Z',
      completed_at: '2026-12-22T02:12:19Z',
    }
    const second = view(
      [
        job({ ...old, id: 1, name: 'build' }),
        job({ id: 2, name: 'race (1)', group: 'race', conclusion: 'success', duration_s: 40, queue_s: 9 }),
        job({ ...old, id: 3, name: 'race (2)', group: 'race' }),
        job({ ...old, id: 4, name: 'deploy', conclusion: 'skipped', started_at: null }),
      ],
      'completed',
    )
    second.run.attempt = 2
    const [own = '', earlier = ''] = shown(second).split('<h3')

    it('lists the jobs it ran first, and the others under the attempt that ran them, with their number', () => {
      expect(rowsOf(own)).toHaveLength(1)
      expect(words(`<h3${earlier}`)).toMatch(/^From attempt.1, not run again 3 /)
      expect(rowsOf(earlier)).toHaveLength(3)
    })

    it('shows what such a job took then, and neither a wait nor a share of this run', () => {
      const [build = ''] = earlier.split('</li>')
      expect(build).toContain('>build<')
      expect(build).toContain(duration(200))
      expect(build).toContain('is-idle')
      expect(build).not.toContain('%')
      expect(own).toContain('%')
    })

    it('counts in its head what this attempt ran', () => {
      const going = view([job({ ...old, id: 1 }), job({ id: 2, status: 'in_progress' })])
      expect(jobsMeta(going, 65)).toBe('0 of 1 job done · running for 1m 05s')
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

    it('leaves the count to the tab once every job ended', () => {
      expect(jobsMeta(view([job({ id: 1 }), job({ id: 2, conclusion: 'failure' })], 'completed'), 65)).toBe(
        '1 failed · took 1m 05s',
      )
    })

    it('has one job, not one jobs', () => {
      expect(jobsMeta(view([job({ id: 1, status: 'in_progress' })]), 0)).toBe('0 of 1 job done')
    })
  })
})
