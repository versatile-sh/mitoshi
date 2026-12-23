import { renderToStaticMarkup } from 'react-dom/server'
import { Provider } from 'react-redux'
import { beforeEach, describe, expect, it, vi } from 'vite-plus/test'
import { createStore } from '../../app/store'
import { InterfacePage } from './InterfacePage'
import { fleetPoint, fleetRepo, rule } from './testData'
import type { FleetInterface } from './types'

const answers = vi.hoisted(() => ({
  fleet: undefined as unknown,
  overview: undefined as unknown,
  scope: [] as unknown[],
}))

vi.mock('./interfaceApi', async (original) => ({
  ...(await original<typeof import('./interfaceApi')>()),
  useFleetInterfaceQuery: (scope: unknown) => {
    answers.scope.push(scope)
    return { currentData: answers.fleet, data: answers.fleet, isError: false, refetch: () => undefined }
  },
}))

vi.mock('../overview/api', async (original) => ({
  ...(await original<typeof import('../overview/api')>()),
  useOverview: () => ({ data: answers.overview }),
}))

vi.mock('../../app/route', async (original) => ({
  ...(await original<typeof import('../../app/route')>()),
  usePlace: () => '/tests/interface',
}))

vi.mock('../../app/urlState', async (original) => ({
  ...(await original<typeof import('../../app/urlState')>()),
  useSearch: () => '',
}))

vi.stubGlobal('location', { pathname: '/tests/interface', search: '' })

const fleet = (over: Partial<FleetInterface> = {}): FleetInterface => ({
  repos: [fleetRepo(), fleetRepo({ repo: 'o/bank' })],
  trend: [fleetPoint(), fleetPoint({ repo: 'o/bank' })],
  views: [
    {
      repo: 'o/shop',
      workflow: 'e2e',
      run_id: 9,
      run_attempt: 1,
      view: '/cart?step=2',
      controls: 8,
      used: 1,
    },
  ],
  rules: [{ ...rule(), repo: 'o/bank', workflow: 'e2e', run_id: 11, run_attempt: 2, runs: 3, checked: 4 }],
  runs: 7,
  runs_partial: 1,
  truncated: false,
  stored_history: true,
  ...over,
})

const draw = (repo?: string): string =>
  renderToStaticMarkup(
    <Provider store={createStore()}>
      <InterfacePage {...(repo ? { repo } : {})} />
    </Provider>,
  ).replaceAll('&amp;', '&')

const words = (html: string): string => html.replaceAll(/<[^>]*>/g, ' ').replaceAll(/\s+/g, ' ')

const links = (html: string): string[] =>
  [...html.matchAll(/href="(\/[^"]*)"/g)].map(([, at = '']) => decodeURIComponent(at))

beforeEach(() => {
  answers.scope.length = 0
  answers.overview = { repos: [{ repo: 'o/shop' }, { repo: 'o/bank' }] }
  answers.fleet = fleet()
})

describe('the interface over time', () => {
  it('opens on every repository, and each row leads into a run', () => {
    const out = draw()
    expect(answers.scope).toEqual([expect.objectContaining({ repo: '' })])
    expect(links(out)).toEqual(
      expect.arrayContaining([
        '/run/o/shop/9/1?tab=tests&tool=interface',
        '/run/o/shop/9/1?tab=tests&tool=interface&page=/cart?step=2',
        '/run/o/bank/11/2?tab=tests&tool=accessibility&rule=color-contrast',
      ]),
    )
    expect(words(out)).toContain('7 runs, 1 partial')
    expect(words(out)).toContain('3 of 4')
  })

  it('asks for the repository that a person picked and no longer names it on each row', () => {
    const out = draw('o/shop')
    expect(answers.scope).toEqual([expect.objectContaining({ repo: 'o/shop' })])
    expect(out).not.toContain('>Repository</th>')
    expect(draw()).toContain('>Repository</th>')
  })

  it('names what is missing for each part', () => {
    answers.fleet = fleet({
      views: [],
      rules: [],
      repos: [fleetRepo({ latest: null, first: null })],
      trend: [],
    })
    const said = words(draw())
    expect(said).toContain('No interface file in these runs')
    expect(said).toContain('No accessibility result in these runs')
    answers.fleet = fleet({ rules: [] })
    expect(words(draw())).toContain('No problem found')
  })

  it('tells a server without a store from a time range without a run', () => {
    answers.fleet = fleet({ repos: [], trend: [], views: [], rules: [] })
    expect(words(draw())).toContain('No run in this time range says anything about the interface')
    answers.fleet = fleet({ repos: [], trend: [], views: [], rules: [], stored_history: false })
    expect(words(draw())).toContain('This server keeps no test history')
  })

  it('says what to do when nothing is followed', () => {
    answers.overview = { repos: [] }
    expect(draw()).not.toContain('interface-trend')
  })
})
