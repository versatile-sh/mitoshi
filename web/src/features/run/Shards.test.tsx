import { renderToStaticMarkup } from 'react-dom/server'
import { Provider } from 'react-redux'
import { describe, expect, it, vi } from 'vite-plus/test'
import { createStore } from '../../app/store'
import type { JobView, RunView, ShardSet } from '../../model/types'
import { Shards } from './Shards'
import type { RunRoute } from './tabs'
import { finding, job, view } from './testViews'

vi.stubGlobal('location', { pathname: '/', search: '' })

const route: RunRoute = { name: 'run', repo: 'o/r', id: 1, attempt: 1, tab: 'shards' }

const part = (group: string, index: number, duration_s: number, over: Partial<JobView> = {}): JobView =>
  job({
    id: group.length * 100 + index,
    name: `${group} (linux, ${index}, 2)`,
    group,
    index,
    duration_s,
    started_at: '2026-12-18T00:00:00Z',
    conclusion: 'success',
    ...over,
  })

const setOf = (like: ShardSet, group: string, balanced: boolean): ShardSet => ({ ...like, group, balanced })

const drawn = (jobs: JobView[], balanced: Readonly<Record<string, boolean>>, findings: string[] = []) => {
  const run = view(jobs)
  const [set] = run.shards ?? []
  const shown: RunView = {
    ...run,
    shards: set ? Object.entries(balanced).map(([group, b]) => setOf(set, group, b)) : [],
    analysis: { ...run.analysis, findings: findings.map((target) => finding({ id: `f-${target}`, target })) },
  }
  return renderToStaticMarkup(
    <Provider store={createStore()}>
      <Shards view={shown} route={route} />
    </Provider>,
  )
}

const words = (html: string): string =>
  html
    .replace(/<[^>]*>/g, ' ')
    .replace(/\s+/g, ' ')
    .trim()

const jobsOf = (html: string): string[] => html.match(/<section class="split"[^]*?<\/section>/g) ?? []

const rowsOf = (html: string): string[] => html.match(/<li class="part-row"[^]*?<\/li>/g) ?? []

describe('the split jobs of a run', () => {
  const both = [
    ...[600, 60].map((s, i) => part('e2e', i + 1, s)),
    ...[60, 60].map((s, i) => part('unit', i, s)),
  ]
  const html = drawn(both, { unit: true, e2e: false }, ['e2e'])

  it('start with what needs work, then what is fine', () => {
    const [first, second] = jobsOf(html).map(words)
    expect(first).toMatch(/^e2e Uneven split Split into 2 parts, each on a machine of its own \(shards\)/)
    expect(second).toMatch(/^unit Even split Split into 2 parts\. They ran equally long\./)
  })

  it('are counted in the head, with those that are split unevenly', () => {
    expect(html).toContain('2 jobs · 1 split unevenly')
    expect(drawn(both, { unit: true, e2e: true })).toContain('2 jobs · all split well')
    expect(drawn(both.slice(0, 2), { e2e: false })).toContain('1 job · split unevenly')
  })

  it('lead to the finding that says how to split a job evenly, and only where there is one', () => {
    const [uneven, even] = jobsOf(html)
    expect(uneven).toMatch(/href="[^"]*tab=insights[^"]*f-e2e[^"]*"[^>]*>How to split it evenly/)
    expect(even).not.toContain('How to split it evenly')
  })

  it('draw every part on one axis, with the average of its job', () => {
    const [uneven = '', even = ''] = jobsOf(html)
    expect(uneven).toContain('--part-even:55.00000000000001%')
    expect(rowsOf(uneven).map((r) => /inline-size:([\d.]+)%/.exec(r)?.[1])).toEqual(['100', '10'])
    expect(rowsOf(even).map((r) => /inline-size:([\d.]+)%/.exec(r)?.[1])).toEqual(['10', '10'])
  })

  it('open the job of a part, and offer its menu on a right click', () => {
    const [row = ''] = rowsOf(html)
    expect(words(row)).toMatch(/^part 1 /)
    expect(row).toMatch(/href="[^"]*tab=jobs[^"]*job=301"/)
    expect(row).toContain('data-context=')
  })

  it('give no verdict before all parts have ended', () => {
    const going = drawn([part('e2e', 1, 60), part('e2e', 2, 60, { status: 'in_progress', conclusion: '' })], {
      e2e: true,
    })
    expect(going).not.toContain('Even split')
    expect(going).not.toContain('split well')
    expect(words(going)).toContain('1 still runs.')
  })
})
