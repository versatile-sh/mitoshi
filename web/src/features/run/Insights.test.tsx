import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it, vi } from 'vite-plus/test'
import type { Finding, RunView } from '../../model/types'
import { Insights } from './Insights'
import type { RunRoute } from './tabs'
import { finding, view } from './testViews'

vi.stubGlobal('location', { pathname: '/', search: '' })

const route = (over: Partial<RunRoute> = {}): RunRoute => ({
  name: 'run',
  repo: 'o/r',
  id: 1,
  attempt: 1,
  tab: 'insights',
  ...over,
})

const slow = finding({ id: 'A', severity: 'high', savings: { seconds: 720, usd: null } })
const queue = finding({
  id: 'B',
  detector: 'PAR006',
  severity: 'low',
  title: '3 jobs waited for a free machine',
  happened: 'They waited 1h 12m in all, one of them 8m 29s.',
  target: 'run',
  job_id: 9,
  step: 4,
  evidence: { jobs: { v: 3, u: 'count' }, total_s: { v: 4345, u: 's' }, worst_s: { v: 509, u: 's' } },
})

const run = (
  findings: Finding[],
  over: Partial<RunView> = {},
  skipped = [{ id: 'RES001', reason: 'nothing was measured on the machines' }],
) => {
  const v = view([], 'completed')
  return { ...v, ...over, analysis: { ...v.analysis, findings, coverage: { sources: ['jobs'], skipped } } }
}

const render = (v: RunView, r = route()): string => renderToStaticMarkup(<Insights view={v} route={r} />)

const panel = (html: string, id: string): string => {
  const at = html.indexOf(`<section id="${id}"`)
  const next = html.indexOf('<section id=', at + 1)
  return html.slice(at, next < 0 ? undefined : next)
}

describe('Insights', () => {
  describe('with findings', () => {
    it('lists them in one panel and shows the worst beside them, each scrolling inside', () => {
      const html = render(run([queue, slow]))
      expect(html).toContain('class="panel-frame pane-insights"')
      expect(html.match(/data-panel-size="fill"/g)).toHaveLength(2)
      expect(panel(html, 'findings').match(/class="finding-row/g)).toHaveLength(2)
      expect(panel(html, 'finding')).toContain('One of 3 jobs runs 2.2 times as long as the others')
    })

    it('opens the one in the address and marks its row', () => {
      const html = render(run([queue, slow]), route({ open: ['B'] }))
      expect(panel(html, 'finding')).toContain('waited for a free machine')
      expect(html.match(/aria-current="true"/g)).toHaveLength(1)
      expect(html).toMatch(/is-selected" aria-current="true"[^>]*>.*?3 jobs waited for a free machine/)
    })

    it('has no link in the list: the answer opens beside it, and the control that leaves says where to', () => {
      const html = render(run([queue]))
      expect(panel(html, 'findings').replace(/<p class="finding-gaps">.*?<\/p>/, '')).not.toContain('<a ')
      expect(panel(html, 'finding')).toMatch(
        /<a [^>]*tab=jobs[^>]*step=4[^>]*class="route-link goes"[^>]*>Open in Jobs</,
      )
    })

    it('has one button for AI, on the open insight: the whole list is copied from its menu', () => {
      expect(render(run([queue, slow])).match(/>[^<]*for AI</g)).toEqual(['>Copy for AI<'])
    })

    it('says each severity once, over the rows that have it, the worst first', () => {
      const html = panel(
        render(run([queue, slow, finding({ id: 'D', severity: 'high', title: 'Another' })])),
        'findings',
      )
      expect([...html.matchAll(/finding-group is-(\w+)"[^>]*>(\w+)/g)].map((m) => [m[1], m[2]])).toEqual([
        ['high', 'High'],
        ['low', 'Low'],
      ])
      expect(html).not.toContain('class="badge')
    })

    it('says each figure once', () => {
      const html = panel(render(run([queue])), 'finding')
      expect(html.match(/8m 29s/g)).toHaveLength(1)
      expect(html).not.toContain('Also measured')
    })
  })

  it('says the chain of jobs once', () => {
    const chain = finding({
      id: 'C',
      detector: 'PAR002',
      title: '2 jobs decide when the run ends',
      target: 'run',
      action: { kind: 'shorten_critical_path', text: 'Shorten the chain.' },
      untrusted: { path: 'build > ci-ok' },
    })
    const html = panel(render(run([chain])), 'finding')
    expect(html.match(/ci-ok/g)).toHaveLength(1)
    expect(html).toContain('build, then ci-ok')
  })

  it('says of an analysis that was stored before it had the sentence only its title', () => {
    const html = panel(render(run([slow])), 'finding')
    expect(html).toContain('One of 3 jobs runs 2.2 times as long as the others')
    expect(html).not.toContain('finding-lead')
    expect(panel(render(run([queue])), 'finding')).toContain('finding-lead')
  })

  describe('with nothing found', () => {
    it('fills the panel and says that the checks ran', () => {
      const html = render(run([]))
      expect(html).toContain('Nothing to fix')
      expect(html).toContain('data-panel-size="fill"')
    })

    it('does not call a run clean while it is going', () => {
      const v = run([])
      expect(render({ ...v, run: { ...v.run, status: 'in_progress' } })).toContain('Nothing found so far')
    })
  })

  it('names what could not be checked and how to add it', () => {
    const html = render(run([slow]))
    expect(html).toContain('Not checked: idle machine (nothing was measured on the machines).')
    expect(html).toContain('How to measure them')
    expect(render(run([slow], { has_samples: true }, []))).not.toContain('Not checked')
  })
})
