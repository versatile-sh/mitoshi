import { renderToStaticMarkup } from 'react-dom/server'
import { Provider } from 'react-redux'
import { describe, expect, it, vi } from 'vite-plus/test'
import { createStore } from '../../app/store'
import type { RunSummary } from '../../model/types'
import { Rows } from './FleetRunsPage'

vi.mock('../../app/urlState', async (original) => ({
  ...(await original<typeof import('../../app/urlState')>()),
  useSearch: () => '',
}))

vi.mock('../../lib/externalStore', async (original) => ({
  ...(await original<typeof import('../../lib/externalStore')>()),
  useExternalStore: <T,>(store: { get: () => T }) => store.get(),
}))

vi.stubGlobal('location', { pathname: '/', search: '' })

const run = (over: Partial<RunSummary>): RunSummary => ({
  provider: 'github',
  repo: 'o/r',
  id: 1,
  attempt: 1,
  workflow: 'ci',
  status: 'completed',
  conclusion: 'success',
  created_at: new Date().toISOString(),
  duration_s: 10,
  jobs_done: 1,
  jobs_total: 1,
  findings: 0,
  ...over,
})

type Props = Parameters<typeof Rows>[0]

const render = (over: Partial<Props>): string => {
  const runs = over.runs ?? []
  return renderToStaticMarkup(
    <Provider store={createStore()}>
      <Rows
        waiting={false}
        runs={runs}
        inRange={runs.length}
        all={[...runs]}
        unreachable={[]}
        failure={null}
        onRetry={() => {}}
        onClear={() => {}}
        {...over}
      />
    </Provider>,
  )
}

const update = (id: number, name: string): RunSummary =>
  run({ id, workflow: 'Dependabot', title: `${name} - Update #${id}` })

describe('FleetRunsPage rows', () => {
  describe('while a repository has not answered', () => {
    const html = render({ waiting: true, unreachable: ['o/a'], runs: [run({})] })

    it('shows the skeleton, so late runs never push the visible rows down', () => {
      expect(html).toContain('class="skeleton"')
      expect(html).not.toContain('<tr')
    })

    it('names no failed repository yet, so the note cannot push the skeleton down', () => {
      expect(html).not.toContain('could not be loaded')
    })
  })

  describe('once every repository has answered', () => {
    it('shows the rows', () => {
      const html = render({ runs: [run({ repo: 'o/a' }), run({ repo: 'o/b', id: 2 })] })
      expect(html).toContain('<tr')
      expect(html).not.toContain('class="skeleton"')
    })

    it('names the repository that failed above the runs of the others', () => {
      const html = render({ unreachable: ['o/b'], runs: [run({ repo: 'o/a' })] })
      expect(html).toContain('The runs of o/b could not be loaded.')
      expect(html).toContain('<tr')
    })

    it('puts the updates of Dependabot in one repository on one line that opens', () => {
      const html = render({ runs: [update(1, 'pip in /.'), update(2, 'npm_and_yarn in /web')] })
      expect(html).toMatch(/<button[^>]*aria-expanded="false"[^>]*><b>Dependabot<\/b> 2 updates/)
      expect(html).toContain('npm, pip')
      expect(html).not.toContain('npm in /web')
    })
  })

  describe('with a long list', () => {
    const runs = Array.from({ length: 80 }, (_, i) => run({ id: i + 1 }))
    const html = render({ runs })

    it('draws the first rows at once and keeps the room of the others', () => {
      expect(html.match(/<tr/g)).toHaveLength(31)
      expect(html).toContain('<tbody style="padding-block-end:calc(50 * var(--row))"')
    })
  })
})
