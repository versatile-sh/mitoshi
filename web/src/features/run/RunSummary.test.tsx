import { renderToStaticMarkup } from 'react-dom/server'
import { Provider } from 'react-redux'
import { describe, expect, it, vi } from 'vite-plus/test'
import { createStore } from '../../app/store'
import type { RunView } from '../../model/types'
import { RunSummary } from './RunSummary'
import type { RunRoute } from './tabs'
import { finding, job, view } from './testViews'

vi.stubGlobal('location', { pathname: '/', search: '' })

const route: RunRoute = { name: 'run', repo: 'o/r', id: 1, attempt: 1 }

const jobs = [job({ id: 7, name: 'build', started_at: '2026-12-18T00:00:05Z' })]

const drawn = (over: Partial<RunView> = {}): string =>
  renderToStaticMarkup(
    <Provider store={createStore()}>
      <RunSummary
        view={{ ...view(jobs, 'completed'), ...over }}
        route={route}
        drift={0}
        onSelect={() => {}}
      />
    </Provider>,
  )

const words = (html: string): string => html.replace(/<[^>]*>/g, ' ').replace(/\s+/g, ' ')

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

  it('marks no job as the open one, because none is open here', () => {
    expect(words(drawn())).toContain('build')
    expect(drawn()).not.toContain('is-selected')
  })

  it('leads from an insight to that insight', () => {
    const v = view(jobs, 'completed')
    const html = drawn({ analysis: { ...v.analysis, findings: [finding({ id: 'F9' })] } })
    expect(html).toMatch(/href="[^"]*tab=insights[^"]*open=F9"/)
  })

  it('says that there is nothing to fix only for the checks that ended', () => {
    expect(words(drawn())).toContain('Nothing to fix: every check')
    expect(words(drawn(view(jobs)))).toContain('Nothing to fix so far')
  })
})
