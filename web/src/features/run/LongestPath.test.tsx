import { renderToStaticMarkup } from 'react-dom/server'
import { Provider } from 'react-redux'
import { describe, expect, it, vi } from 'vite-plus/test'
import { createStore } from '../../app/store'
import type { JobView, RunView, StepView, Trend } from '../../model/types'
import { LongestPath } from './LongestPath'
import css from './bars.css?raw'
import type { RunRoute } from './tabs'
import { job, view } from './testViews'

vi.stubGlobal('location', { pathname: '/', search: '' })

const route: RunRoute = { name: 'run', repo: 'o/r', id: 1, attempt: 1 }

const at = (s: number): string => new Date(Date.UTC(2026, 11, 18) + s * 1000).toISOString()

const link = (id: number, name: string, from: number, to: number): JobView =>
  job({ id, name, critical: true, started_at: at(from), duration_s: to - from, queue_s: from })

const step: StepView = {
  number: 3,
  name: 'Unit tests',
  status: 'completed',
  conclusion: 'success',
  duration_s: 20,
  pct_of_job: 80,
  kind: 'other',
}

const usual = (over: Partial<Trend>): Trend => ({
  n: 3,
  p50_s: 20,
  p90_s: 30,
  delta_s: 5,
  delta_pct: 25,
  verdict: 'same',
  ...over,
})

const three = [link(1, 'build', 25, 50), link(2, 'browser', 50, 75), link(3, 'gate', 98, 100)]

const drawnOf = (shown: RunView, rows = Infinity): string =>
  renderToStaticMarkup(
    <Provider store={createStore()}>
      <LongestPath view={shown} route={route} rows={rows} />
    </Provider>,
  )

const drawn = (jobs: JobView[], rows = Infinity, status: RunView['run']['status'] = 'completed'): string =>
  drawnOf(view(jobs, status), rows)

const inAttempt2 = (jobs: JobView[]): RunView => {
  const all = view(jobs, 'completed')
  return { ...all, run: { ...all.run, attempt: 2 } }
}

const rowsOf = (html: string): string[] => html.match(/<li class="path-row"[^]*?<\/li>/g) ?? []

const words = (html: string): string =>
  html
    .replace(/<[^>]*>/g, ' ')
    .replace(/\s+/g, ' ')
    .trim()

describe('LongestPath', () => {
  const html = drawn(three)

  it('has one row for each job of the path, in the order of time, with its wait and its time', () => {
    expect(rowsOf(html).map(words)).toEqual([
      'build Waited 25s Ran 25s',
      'browser Waited 0s Ran 25s',
      'gate Waited 23s Ran 2s',
    ])
  })

  it('draws the wait and the work of a job where they were in the run', () => {
    const [first, second, last] = rowsOf(html)
    expect(first).toContain('class="bar bar-wait" style="inset-inline-end:75%;inline-size:25%"')
    expect(second).not.toContain('class="bar bar-wait"')
    expect(first).toContain('class="bar bar-work" style="inset-inline-start:25%;inline-size:25%"')
    expect(last).toContain('class="bar bar-work" style="inset-inline-start:98%;inline-size:2%"')
  })

  it('names the step of a job that took longest, with its time', () => {
    const named = drawn([{ ...link(1, 'build', 25, 50), step_views: [step] }])
    expect(words(rowsOf(named)[0] ?? '')).toBe('build Unit tests 20s Waited 25s Ran 25s')
  })

  it('adds up work and waiting in its head', () => {
    expect(words(html)).toContain('52s of work, 48s of waiting')
  })

  it('lets a click on the drawing through to the link of its row', () => {
    expect(/\.bar-track \{[^}]*\}/.exec(css)?.[0]).toContain('pointer-events: none')
  })

  it('opens a job of it, and offers the menu of a job on a right click', () => {
    expect(rowsOf(html)[1]).toMatch(/href="[^"]*tab=jobs[^"]*job=2"/)
    expect(rowsOf(html)[1]).toContain('data-context=')
  })

  it('says beside a job what it took before, and marks one that is clearly slower', () => {
    const before = drawn([
      { ...link(1, 'build', 25, 50), trend: usual({ verdict: 'worse' }) },
      { ...link(2, 'browser', 50, 75), trend: usual({ n: 1, verdict: 'unknown' }) },
      { ...link(3, 'gate', 98, 100), trend: usual({ n: 0, p50_s: 0, verdict: 'unknown' }) },
    ])
    const [slower, once, never] = rowsOf(before)
    expect(words(slower ?? '')).toBe('build Waited 25s Ran 25s usually 20s')
    expect(slower).toContain('class="path-ran is-slower"')
    expect(words(once ?? '')).toBe('browser Waited 0s Ran 25s last time 20s')
    expect(once).not.toContain('is-slower')
    expect(words(never ?? '')).toBe('gate Waited 23s Ran 2s')
  })

  it('counts the jobs that are not on the path once the run is over', () => {
    const others = [
      { ...link(4, 'lint', 3, 9), critical: false },
      { ...link(5, 'docs', 3, 8), critical: false },
      job({ id: 6, name: 'deploy', conclusion: 'skipped' }),
    ]
    const ended = words(drawn([...three, ...others]))
    expect(ended).toContain(
      '2 other jobs ran beside these and did not make the run longer. 1 job did not run.',
    )
    expect(words(html)).not.toContain('did not')
    expect(words(drawn([...three, ...others], Infinity, 'in_progress'))).not.toContain('did not')
  })

  it('counts apart the jobs that were not run again, and leads to the attempt that ran them', () => {
    const lint = { ...link(4, 'lint', 3, 9), critical: false }
    const old = { ...link(5, 'docs', 3, 8), critical: false, kept: true, duration_s: 0 }
    const again = drawnOf(inAttempt2([...three, lint, old]))
    expect(words(again)).toContain(
      '1 other job ran beside these and did not make the run longer. 1 job did not run again; its result is from attempt 1 .',
    )
    expect(again).toContain('href="/run/o/r/1/1?tab=summary"')
    expect(words(drawnOf(inAttempt2([...three, old, { ...old, id: 6 }])))).toContain(
      '2 jobs did not run again; their results are from attempt 1 .',
    )
  })

  it('keeps the longest where there is no room, and counts the rest', () => {
    const short = drawn(three, 2)
    expect(rowsOf(short).map((r) => words(r).split(' ')[0])).toEqual(['build', 'browser'])
    expect(short).toContain('1 shorter job not shown here.')
    expect(html).not.toContain('not shown here')
  })

  it('speaks of a run that goes on as of one that goes on', () => {
    const running = link(2, 'browser', 50, 60)
    const steps = [{ ...step, status: 'in_progress' as const, duration_s: 4 }]
    const now = drawn(
      [link(1, 'build', 25, 50), { ...running, status: 'in_progress', step_views: steps }],
      Infinity,
      'in_progress',
    )
    expect(now).toContain('What takes the time')
    expect(words(rowsOf(now)[1] ?? '')).toContain('Now: Unit tests')
  })

  it('says why it is empty', () => {
    expect(drawn([])).toContain('No job ran')
    expect(drawn([], Infinity, 'in_progress')).toContain('No job has started yet')
  })
})
