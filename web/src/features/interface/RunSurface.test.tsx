import { renderToStaticMarkup } from 'react-dom/server'
import { Provider } from 'react-redux'
import { beforeEach, describe, expect, it, vi } from 'vite-plus/test'
import type { TestsFocus } from '../../app/route'
import { createStore } from '../../app/store'
import { e2eRun, e2eTest } from '../e2e/testData'
import type { E2EReport } from '../e2e/types'
import { RunSurface } from './RunSurface'
import { ACCESSIBILITY, INTERFACE, useSurfaces } from './sources'
import {
  base,
  control,
  mapControl,
  problem,
  rule,
  runAccess,
  runInterface,
  viewMap,
  viewRow,
} from './testData'
import type { RunAccess, RunInterface, ViewMap } from './types'

type Answers = {
  controls: RunInterface | undefined
  problems: RunAccess | undefined
  map: ViewMap | undefined
  reading: boolean
  error: unknown
  mapError: unknown
}

const answers = vi.hoisted((): { now: Answers; wide: boolean } => ({
  now: {
    controls: undefined,
    problems: undefined,
    map: undefined,
    reading: false,
    error: undefined,
    mapError: undefined,
  },
  wide: true,
}))

const asked = (currentData: unknown, error: unknown = answers.now.error) => ({
  currentData,
  isError: error !== undefined,
  error,
  reading: answers.now.reading,
  refetch: () => undefined,
})

vi.mock('./interfaceApi', async (original) => ({
  ...(await original<typeof import('./interfaceApi')>()),
  useRunInterface: () => asked(answers.now.controls),
  useRunAccess: () => asked(answers.now.problems),
  useViewMap: () => asked(answers.now.map, answers.now.mapError),
}))

vi.mock('../../lib/media', async (original) => ({
  ...(await original<typeof import('../../lib/media')>()),
  useMedia: () => answers.wide,
}))

vi.mock('../../app/route', async (original) => ({
  ...(await original<typeof import('../../app/route')>()),
  usePlace: () => '/',
}))

vi.mock('../../app/urlState', async (original) => ({
  ...(await original<typeof import('../../app/urlState')>()),
  useSearch: () => '',
}))

vi.stubGlobal('location', { pathname: '/', search: '', href: 'https://ci.example/' })

const run = { repo: 'o/shop', id: 42, attempt: 1 }

const draw = (source: string, focus: TestsFocus = {}, report?: E2EReport): string =>
  renderToStaticMarkup(
    <Provider store={createStore()}>
      <RunSurface
        source={source}
        run={run}
        route={{ name: 'run', ...run, tab: 'tests' }}
        report={report}
        focus={focus}
        onFocus={() => undefined}
      />
    </Provider>,
  )
    .replaceAll('&quot;', '"')
    .replaceAll('&#x27;', "'")
    .replaceAll('&amp;', '&')

const words = (html: string): string =>
  html
    .replaceAll('<wbr/>', '')
    .replaceAll(/<[^>]*>/g, ' ')
    .replaceAll(/\s+/g, ' ')

const links = (html: string): string[] =>
  [...html.matchAll(/href="([^"]*)"/g)].map(([, at = '']) => decodeURIComponent(at))

const opened = (html: string): string => words(html.split('class="e2e-one"')[1] ?? '')

beforeEach(() => {
  answers.now = {
    controls: undefined,
    problems: undefined,
    map: undefined,
    reading: false,
    error: undefined,
    mapError: undefined,
  }
  answers.wide = true
})

const Offered = ({ tools }: { tools: readonly string[] | null }) => (
  <>
    {useSurfaces(run, tools)
      .map((s) => s.label)
      .join(', ')}
  </>
)

const offered = (tools: readonly string[] | null): string => renderToStaticMarkup(<Offered tools={tools} />)

describe('the views about the interface that a run offers', () => {
  it('are both when a tool of the run opens pages, also before their files are read', () => {
    expect(offered(['go', 'cypress'])).toBe('Interface, Accessibility')
    expect(offered(null)).toBe('')
  })

  it('are those of its files when no tool of the run opens pages', () => {
    expect(offered(['go'])).toBe('')
    answers.now.controls = runInterface({ sources: [] })
    expect(offered(['go'])).toBe('')
    answers.now.controls = runInterface({ total: null, sources: ['axe.zip'] })
    expect(offered(['go'])).toBe('Accessibility')
    answers.now.controls = runInterface({ sources: ['interface.zip'] })
    expect(offered([])).toBe('Interface, Accessibility')
  })
})

describe('the view Interface of a run', () => {
  it('leads from the figures and from each view to what they count', () => {
    answers.now.controls = runInterface({
      base: base(),
      change: { fresh: 3, untested: 2, lost: 1 },
      total: { controls: 4, used: 3 },
      views: [viewRow({ fresh: 3, untested: 2, state: 'new', problems: 0 })],
      shared: { controls: 6, used: 1 },
      unopened: [{ view: '/help', from: ['/cart'] }],
    })
    const out = draw(INTERFACE)
    const said = words(out)
    expect(said).toContain('3 of 4 controls')
    expect(said).toContain('of 3 new controls against run #7')
    expect(said).toContain('1 more linked, never opened')
    expect(said).toContain('2 new without a test · 1 of 4 used')
    expect(said).toContain('Linked from Cart /help')
    expect(said).toContain('Header, navigation, tabs and other shared parts')
    expect(links(out)).toEqual(
      expect.arrayContaining([
        expect.stringContaining('list=controls&state=new'),
        expect.stringContaining('list=controls&state=lost'),
        expect.stringContaining('page=/cart'),
        expect.stringContaining('list=controls&place=shared'),
      ]),
    )
  })

  it('does not call anything new without a base, and says why there is none', () => {
    answers.now.controls = runInterface()
    const said = words(draw(INTERFACE))
    expect(said).toContain('Not available. The base branch has no earlier run of this workflow.')
    expect(said).not.toContain('New controls')
  })

  it('shows no move while a part of the run is missing', () => {
    const data = runInterface({
      base: base({ total: { controls: 4, used: 4 } }),
      change: { fresh: 0, untested: 0, lost: 0 },
    })
    answers.now.controls = data
    expect(words(draw(INTERFACE))).toContain('75 points')
    answers.now.controls = { ...data, gaps: ['still_running'] }
    const said = words(draw(INTERFACE))
    expect(said).not.toContain('75 points')
    expect(said).toContain('1 of 4 controls so far')
  })

  it('lists the controls with their role, their signs and a link to their view', () => {
    answers.now.controls = runInterface({
      controls: [
        control({ id: 'a', name: '<b>Apply</b>', state: 'new' }),
        control({ id: 'b', name: 'Search', view: '', views: 3, on: '/', tests: 2 }),
      ],
      total: { controls: 2, used: 1 },
      base: base(),
      change: { fresh: 1, untested: 1, lost: 0 },
    })
    const out = draw(INTERFACE, { list: 'controls' })
    expect(out).toContain('&lt;b&gt;Apply&lt;/b&gt;')
    expect(words(out)).toContain('New button · Cart')
    expect(words(out)).toContain('button · 3 views')
    expect(links(out)).toEqual(
      expect.arrayContaining([
        expect.stringContaining('page=/cart&control=a'),
        expect.stringContaining('page=/&control=b'),
      ]),
    )
  })

  it('has the view that needs a test most open beside the list, and in a narrow window only the list', () => {
    answers.now.controls = runInterface({
      views: [viewRow({ view: '/done', used: 4 }), viewRow({ view: '/idle', used: 0 })],
    })
    answers.now.map = viewMap({ view: '/idle' })
    const out = draw(INTERFACE)
    expect(opened(out)).toContain('/idle')
    expect([...out.matchAll(/e2e-row-test is-open/g)]).toHaveLength(1)
    answers.wide = false
    expect(draw(INTERFACE)).not.toContain('e2e-one')
  })

  it('has the first control picked out on the map of its view', () => {
    answers.now.controls = runInterface({ controls: [control({ id: 'pay', on: '/cart' })] })
    answers.now.map = viewMap({ controls: [mapControl({ id: 'pay' }), mapControl({ id: 'help' })] })
    const out = draw(INTERFACE, { list: 'controls' })
    expect(out).toMatch(/aria-selected="true"[^>]*data-control="pay"/)
    expect(out).toMatch(/id="control-pay"[^>]*>\s*<button[^>]*aria-expanded="true"/)
  })

  it('says that a filter leaves nothing, and what to do without files', () => {
    answers.now.controls = runInterface()
    expect(words(draw(INTERFACE, { list: 'controls', q: 'nowhere' }))).toContain(
      'No control matches these filters',
    )
    expect(words(draw(INTERFACE, { q: 'nowhere' }))).toContain('No view matches these filters')
    answers.now.controls = runInterface({ total: null, views: [], controls: [] })
    const out = draw(INTERFACE)
    expect(words(out)).toContain('This run left no file about the interface')
    expect(out).toMatch(/<button[^>]*>(?:<[^>]*>)*Read how to set it up/)
    expect(links(out)).toContainEqual(
      expect.stringMatching(/^\/run\/versatile-sh\/vtc\/.*tool=interface&(?:amp;)?demo=$/),
    )
  })

  it('waits while the server reads, and shows what went wrong', () => {
    answers.now.reading = true
    expect(words(draw(INTERFACE))).toContain('This page checks again by itself')
    answers.now.reading = false
    answers.now.error = { status: 502, data: { error: { code: 'upstream', message: 'GitHub is away' } } }
    expect(draw(INTERFACE)).toContain('role="alert"')
  })
})

describe('a view on its map', () => {
  const report: E2EReport = {
    repo: 'o/shop',
    run_id: 42,
    run_attempt: 1,
    runs: [e2eRun({ tests: [e2eTest({ id: 't1' })] })],
    coverage: [],
    base_branch: '',
    can_read_detail: true,
    jira: null,
  }

  beforeEach(() => {
    answers.now.controls = runInterface()
  })

  it('has every control as a box and as a row, and the open one with its tests', () => {
    answers.now.map = viewMap({
      controls: [
        mapControl({
          id: 'pay',
          tests: 1,
          used_by: [0],
          places: [{ screen: 0, box: [128, 100, 256, 40], look: true }],
        }),
        mapControl({
          id: 'help',
          name: 'Help',
          role: 'link',
          places: [{ screen: 0, box: [0, 0, 60, 20], look: true }],
        }),
      ],
    })
    const out = draw(INTERFACE, { page: '/cart', control: 'pay' }, report)
    expect([...out.matchAll(/role="option"/g)]).toHaveLength(2)
    expect(out).toContain('aria-label="Pay, button, used by 1 test"')
    expect(out).toContain('aria-label="Help, link, not used by a test"')
    expect(out).toContain('--x:10%;--y:5%;--w:20%;--h:2%')
    expect([...out.matchAll(/role="option"[^>]*tabindex="0"/gi)]).toHaveLength(1)
    const said = words(out)
    expect(said).toContain('Used by 1 test')
    expect(said).toContain('Cart › pays')
    expect(links(out)).toEqual(expect.arrayContaining([expect.stringContaining('tool=playwright&test=t1')]))
  })

  it('names the tests that open the view when none used the control, without a link to a test the run does not list', () => {
    answers.now.map = viewMap()
    const out = draw(INTERFACE, { page: '/cart', control: 'c1' })
    expect(words(out)).toContain('These tests open the view and could use it')
    expect(links(out).some((l) => l.includes('test=t1'))).toBe(false)
  })

  it('keeps what a person has to judge apart from the problems of a control', () => {
    answers.now.map = viewMap({
      controls: [mapControl({ doubts: [0] })],
      problems: [problem({ id: 'p2', review: true })],
    })
    answers.now.problems = runAccess()
    const out = draw(INTERFACE, { page: '/cart', control: 'c1' })
    expect(words(out)).toContain('For a person to judge')
    expect(words(out)).not.toContain('1 accessibility problem')
    expect(words(out)).not.toContain('Used Not used Problem')
    expect(links(out)).toEqual(
      expect.arrayContaining([expect.stringContaining('tool=accessibility&problem=p2')]),
    )
  })

  it('leads from a problem of a control to the problem', () => {
    answers.now.map = viewMap({ controls: [mapControl({ problems: [0] })], problems: [problem()] })
    answers.now.problems = runAccess()
    const out = draw(INTERFACE, { page: '/cart', control: 'c1' })
    expect(words(out)).toContain('Text must have enough contrast')
    expect(links(out)).toEqual(
      expect.arrayContaining([expect.stringContaining('tool=accessibility&problem=p1')]),
    )
  })

  it('says that nobody opened a view that is not there', () => {
    answers.now.mapError = { status: 404, data: { error: { code: 'not_found', message: 'no such view' } } }
    const out = draw(INTERFACE, { page: '/nowhere' })
    expect(opened(out)).toContain('No test of this run opened this view')
    expect(out).toContain('/cart')
  })
})

describe('the view Accessibility of a run', () => {
  it('counts what is new apart and never names a score', () => {
    answers.now.problems = runAccess({
      base: base(),
      change: { fresh: 1, known: 2, unknown: 1, fixed: 1 },
      total: [
        { severity: 'serious', count: 2 },
        { severity: 'minor', count: 1 },
      ],
      fixed: [problem({ id: 'gone' })],
      checks: [
        { view: '/cart', tool: 'axe', checks: 2, failed: 1 },
        { view: '/', tool: 'axe', checks: 1, failed: 1 },
      ],
    })
    const out = draw(ACCESSIBILITY)
    const said = words(out)
    expect(said).toContain('against run #7, 1 not compared')
    expect(said).toContain('2 serious, 1 minor')
    expect(said).toContain('2 known problems left')
    expect(said).toContain('by axe-core 4.10.0, 2 checks failed')
    expect(said).not.toMatch(/score of|points/i)
    expect(links(out)).toEqual(
      expect.arrayContaining([expect.stringContaining('state=new'), expect.stringContaining('list=fixed')]),
    )
  })

  it('opens a problem on what the tool said, the help of its maker and the map', () => {
    answers.now.problems = runAccess({ problems: [problem({ message: 'Expected <4.5:1>' })] })
    answers.now.controls = runInterface()
    const out = draw(ACCESSIBILITY, { problem: 'p1' })
    expect(out).toContain('Expected &lt;4.5:1&gt;')
    expect(out).toContain('href="https://dequeuniversity.com/rules/axe/4.10/color-contrast"')
    expect(words(out)).toContain('1.4.3 Contrast (Minimum) (level AA)')
    expect(links(out)).toEqual(
      expect.arrayContaining([expect.stringContaining('tool=interface&page=/cart&control=c1')]),
    )
  })

  it('has no link to a map that does not exist, and tells a reader why the message is not there', () => {
    answers.now.problems = runAccess({ can_read_detail: false })
    const out = draw(ACCESSIBILITY, { problem: 'p1' })
    expect(links(out).some((l) => l.includes('page='))).toBe(false)
    expect(words(out)).toContain('needs the export permission')
  })

  it('keeps what a person has to judge out of the numbers, in a list of its own', () => {
    answers.now.problems = runAccess({
      review: 1,
      problems: [problem(), problem({ id: 'p2', name: 'Unsure', review: true })],
    })
    expect(words(draw(ACCESSIBILITY))).not.toContain('Unsure')
    expect(words(draw(ACCESSIBILITY, { list: 'review' }))).toContain('Unsure')
    expect(words(draw(ACCESSIBILITY, { problem: 'p2' }))).toContain('Unsure')
  })

  it('puts the problems under their rule and opens the first of them', () => {
    answers.now.problems = runAccess({
      rules: [rule(), rule({ id: 'label', title: 'Fields must have a label' })],
      problems: [
        problem({ id: 'a', name: 'Pay' }),
        problem({ id: 'b', name: 'Coupon', rule: 'label' }),
        problem({ id: 'c', name: 'Help' }),
      ],
    })
    const out = draw(ACCESSIBILITY)
    const [first = '', second = ''] = out.split('<tbody').slice(1)
    expect(words(`<${first}`)).toMatch(/Text must have enough contrast.*Pay.*Help/)
    expect(first).toContain('color-contrast, axe, 1.4.3 AA')
    expect(words(`<${second}`)).toMatch(/Fields must have a label.*Coupon/)
    expect(opened(out)).toContain('button “Pay”')
    expect(links(out)).toEqual(expect.arrayContaining([expect.stringContaining('problem=c')]))
  })

  it('shows the first problems of a rule that has many, and always the open one', () => {
    const many = Array.from({ length: 12 }, (_, i) => problem({ id: `p${i}`, name: `Field ${i}` }))
    answers.now.problems = runAccess({
      problems: [...many, problem({ id: 'z', name: 'Coupon', rule: 'label' })],
      total: [{ severity: 'serious', count: 13 }],
    })
    const rows = (focus: TestsFocus) => links(draw(ACCESSIBILITY, focus)).filter((l) => /problem=p/.test(l))
    expect(rows({})).toHaveLength(8)
    expect(rows({ problem: 'p11' })).toHaveLength(9)
    expect(words(draw(ACCESSIBILITY))).toContain('Show 4 more of this rule')
  })

  it('does not call a run without results clean', () => {
    answers.now.problems = runAccess({ total: null, problems: [], rules: [] })
    expect(words(draw(ACCESSIBILITY))).toContain('This run left no accessibility result')
    answers.now.problems = runAccess({ total: [], problems: [], rules: [] })
    expect(words(draw(ACCESSIBILITY))).toContain('They see only a part of what can be wrong')
  })
})
