import { renderToStaticMarkup } from 'react-dom/server'
import { Provider } from 'react-redux'
import { describe, expect, it, vi } from 'vite-plus/test'
import { createStore } from '../../app/store'
import type { RunView } from '../../model/types'
import type { Failure } from '../diagnosis/types'
import { RunSummary } from './RunSummary'
import type { RunRoute } from './tabs'
import { finding, job, view } from './testViews'

vi.stubGlobal('location', { pathname: '/', search: '' })

const route: RunRoute = { name: 'run', repo: 'o/r', id: 1, attempt: 1 }

const jobs = [
  job({ id: 7, name: 'build', started_at: '2026-12-18T00:00:05Z', critical: true }),
  job({ id: 8, name: 'lint', started_at: '2026-12-18T00:00:05Z', duration_s: 4 }),
]

const broken: Failure = {
  id: 'f1',
  job_id: 7,
  kind: 'test',
  title: 'Checkout failed',
  message: '',
  hint: '',
  excerpt: null,
}

const drawn = (over: Partial<RunView> = {}, failures: Failure[] | null = []): string =>
  renderToStaticMarkup(
    <Provider store={createStore()}>
      <RunSummary view={{ ...view(jobs, 'completed'), ...over }} route={route} failures={failures} />
    </Provider>,
  )

const words = (html: string): string => html.replace(/<[^>]*>/g, ' ').replace(/\s+/g, ' ')

const quiet = (n: number) => Array.from({ length: n }, (_, i) => finding({ id: `q${i}`, severity: 'info' }))

const withFinding = (): Partial<RunView> => {
  const { analysis } = view(jobs, 'completed')
  return { analysis: { ...analysis, findings: [finding({ id: 'F9' })] } }
}

describe('RunSummary', () => {
  describe('of a run that nobody measured', () => {
    it('has one line about it and no empty figure', () => {
      const html = drawn()
      expect(html.match(/class="not-measured"/g)).toHaveLength(1)
      expect(html).not.toContain('id="stat-cpu"')
      expect(html).not.toContain('inert')
    })

    it('does not speak of the whole run while it is going', () => {
      expect(words(drawn(view(jobs)))).toContain('were not measured in this run so far')
    })
  })

  it('shows the jobs that set how long the run took, not the list that the tab Jobs has', () => {
    const html = drawn()
    expect(html).toContain('What took the time')
    expect(html).toMatch(/href="[^"]*tab=jobs[^"]*job=7"/)
    expect(html).not.toContain('>lint<')
    expect(html).not.toContain('class="job-row')
  })

  describe('of a run that something broke', () => {
    it('starts what to fix with the failure', () => {
      const text = words(drawn(withFinding(), [broken]))
      expect(text.indexOf('Checkout failed')).toBeGreaterThan(text.indexOf('What to fix first'))
      expect(text.indexOf('Checkout failed')).toBeLessThan(text.indexOf('One of 3 jobs runs'))
    })

    it('waits for the reasons, so that nothing moves and nothing wrong is said', () => {
      const html = drawn(withFinding(), null)
      expect(html).toContain('What to fix first')
      expect(html).not.toContain('Nothing to fix')
      expect(html).not.toContain('class="brief-row"')
    })
  })

  describe('of a run without anything to fix', () => {
    it('says so in one line, and only of what ran', () => {
      expect(words(drawn())).toContain('Nothing to fix: no failure, no waste and no slowdown')
      expect(words(drawn(view(jobs)))).toContain('Nothing to fix so far')
      const { run } = view(jobs, 'completed')
      expect(words(drawn({ run: { ...run, conclusion: 'cancelled' } }))).toContain(
        'Nothing to fix in what ran before this run was cancelled',
      )
    })

    it('explains the insights that the tab still counts', () => {
      const { analysis } = view(jobs, 'completed')
      const text = (n: number) => words(drawn({ analysis: { ...analysis, findings: quiet(n) } }))
      expect(text(1)).toContain('Its one insight only describes the run.')
      expect(text(6)).toContain('Its 6 insights only describe the run.')
      expect(text(0)).not.toContain('describe')
    })

    it('leaves its place to what took the time', () => {
      expect(drawn()).not.toContain('id="top-insights"')
    })
  })
})
