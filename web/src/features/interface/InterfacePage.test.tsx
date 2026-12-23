import { renderToStaticMarkup } from 'react-dom/server'
import { Provider } from 'react-redux'
import { beforeEach, describe, expect, it, vi } from 'vite-plus/test'
import type { InterfaceRoute } from '../../app/route'
import { createStore } from '../../app/store'
import { ruleKey, viewKey } from './fleet'
import { InterfacePage } from './InterfacePage'
import { fleetInterface, fleetRepo, fleetRule, fleetView } from './testData'

const answers = vi.hoisted(() => ({
  fleet: undefined as unknown,
  none: false,
  scope: [] as unknown[],
  wide: false,
  phone: false,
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
  useNoneFollowed: () => answers.none,
}))

vi.mock('../../lib/media', async (original) => ({
  ...(await original<typeof import('../../lib/media')>()),
  useMedia: (query: string) => (query.includes('max-width') ? answers.phone : answers.wide),
  useRoomForLists: () => answers.wide,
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

const draw = (at: Omit<InterfaceRoute, 'name'> = {}): string =>
  renderToStaticMarkup(
    <Provider store={createStore()}>
      <InterfacePage route={{ name: 'interface', ...at }} />
    </Provider>,
  ).replaceAll('&amp;', '&')

const words = (html: string): string =>
  html
    .replaceAll('<wbr/>', '')
    .replaceAll(/<[^>]*>/g, ' ')
    .replaceAll(/\s+/g, ' ')

const links = (html: string): string[] =>
  [...html.matchAll(/href="(\/[^"]*)"/g)].map(([, at = '']) => decodeURIComponent(at.replaceAll('+', ' ')))

beforeEach(() => {
  answers.scope.length = 0
  answers.wide = false
  answers.phone = false
  answers.none = false
  answers.fleet = fleetInterface()
})

describe('the interface of the fleet', () => {
  it('opens on every repository with what its newest runs say together', () => {
    const said = words(draw())
    expect(answers.scope).toEqual([{ org: '', since: '24h' }])
    expect(said).toContain('Controls in use 50 % 10 points 10 of 20 controls in 2 newest runs')
    expect(said).toContain('2 serious on 4 views')
    expect(said).toContain('7 runs of 2 workflows, 1 partial')
  })

  it('leaves the row of the tabs to the tabs on a phone, where the chart says how many runs it has', () => {
    answers.phone = true
    const said = words(draw())
    expect(said).toContain('Accessibility 1 Controls in use')
    expect(said).toMatch(/Over time( \S+)? 7 runs/)
    expect(draw()).toContain('Read from 7 runs of 2 workflows, 1 partial.')
  })

  it('opens a view and a rule in the lists of this page, and a workflow in its newest run', () => {
    const { views, rules } = fleetInterface()
    expect(links(draw())).toEqual(
      expect.arrayContaining([
        ...views.map((v) => `/tests/interface?tab=views&open=${viewKey(v)}`),
        ...rules.map((r) => `/tests/interface?tab=accessibility&open=${ruleKey(r)}`),
      ]),
    )
    expect(links(draw({ tab: 'workflows' }))).toContain('/run/o/shop/9/1?tab=tests&tool=interface')
  })

  it('asks for the repository that a person picked and no longer names it on each row', () => {
    const out = draw({ only: 'o/shop' })
    expect(answers.scope).toEqual([expect.objectContaining({ repo: 'o/shop' })])
    expect(out).not.toContain('>Repository</th>')
    expect(draw()).toContain('>Repository</th>')
  })

  it('says how many rows each list has, also when the server sent only the first', () => {
    answers.fleet = fleetInterface({ counts: { views: 812, untouched: 40, rules: 1 } })
    const said = words(draw({ tab: 'views' }))
    expect(said).toContain('View 812')
    expect(said).toContain('The first 1 of 812 rows are shown.')
    expect(words(draw({ tab: 'accessibility' }))).not.toContain('rows are shown')
  })

  it('names what is missing for each part', () => {
    answers.fleet = fleetInterface({
      views: [],
      rules: [],
      repos: [fleetRepo({ latest: null, first: null })],
      trend: [],
    })
    const said = words(draw())
    expect(said).toContain('No interface file in these runs')
    expect(said).toContain('No accessibility result in these runs')
    answers.fleet = fleetInterface({ rules: [] })
    expect(words(draw())).toContain('No problem found')
  })

  it('tells a server without a store from a time range without a run', () => {
    const none = { repos: [], trend: [], views: [], rules: [] }
    answers.fleet = fleetInterface(none)
    expect(words(draw())).toContain('No run in this time range says anything about the interface')
    answers.fleet = fleetInterface({ ...none, stored_history: false })
    expect(words(draw())).toContain('This server keeps no test history')
  })

  it('says what to do when nothing is followed', () => {
    answers.none = true
    expect(draw()).not.toContain('interface-trend')
  })
})

describe('a list about the interface with room beside it', () => {
  beforeEach(() => {
    answers.wide = true
  })

  it('has the first view open until the address names one', () => {
    const other = fleetView({ view: '/orders', run_number: 8 })
    answers.fleet = fleetInterface({ views: [fleetView(), other] })
    const first = draw({ tab: 'views' })
    expect(first).toMatch(/<tr class="is-open">.*?Cart/s)
    expect(words(first)).toContain('In the newest run, e2e #3')
    const named = draw({ tab: 'views', open: viewKey(other) })
    expect(named).toMatch(/<tr class="is-open">.*?Orders/s)
    expect(words(named)).toContain('In the newest run, e2e #8')
  })

  it('says of a rule in how many runs it came back, and that it is gone when the newest run has none', () => {
    const said = words(draw({ tab: 'accessibility' }))
    expect(said).toContain('of 4 runs that checked pages')
    expect(said).toContain('Found in the newest run, e2e #3')
    answers.fleet = fleetInterface({ rules: [fleetRule({ problems: 0, views: 0 })] })
    const gone = words(draw({ tab: 'accessibility' }))
    expect(gone).toContain('gone from the newest run')
    expect(gone).toContain('Last found in e2e #3')
  })
})
