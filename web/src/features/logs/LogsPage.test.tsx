import { renderToStaticMarkup } from 'react-dom/server'
import { beforeEach, describe, expect, it, vi } from 'vite-plus/test'

const picked = vi.hoisted((): { repo: string[] } => ({ repo: [] }))

vi.mock('../../app/variables', async (original) => ({
  ...(await original<typeof import('../../app/variables')>()),
  useVariables: () => ({ repo: picked.repo, workflow: [], branch: [] }),
}))
vi.mock('../fleet/api', async (original) => ({
  ...(await original<typeof import('../fleet/api')>()),
  useRepoList: () => ['o/a', 'o/b'],
}))
vi.mock('../failures/fleetApi', () => ({ useFailedReads: () => ({ read: 1, total: 1, reading: 0 }) }))
vi.mock('./LogSearch', () => ({
  LogSearch: ({ fleet }: { fleet?: boolean }) => <p>{fleet ? 'repository / job' : 'job / step'}</p>,
}))

const { LogsPage } = await import('./LogsPage')

const placed = (...repo: string[]): string => {
  picked.repo = repo
  return renderToStaticMarkup(<LogsPage />)
}

describe('LogsPage', () => {
  beforeEach(() => vi.stubGlobal('location', { pathname: '/logs', search: '' }))

  it('places a line by its repository while several are searched', () => {
    expect(placed()).toContain('repository / job')
    expect(placed('o/a', 'o/b')).toContain('repository / job')
  })
  it('does not repeat the one repository that is picked on every line', () => {
    expect(placed('o/a')).toContain('job / step')
  })
})
