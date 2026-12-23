import { renderToStaticMarkup } from 'react-dom/server'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vite-plus/test'
import { ConfigProvider } from '../../app/config'
import type { TestsFocus } from '../../app/route'
import type { LiveSpec, LiveTrouble } from './liveResults'
import { LiveSuite } from './LiveSuite'
import type { LiveMachine, LiveTotals, LiveView } from './liveView'

vi.mock('../../app/route', async (original) => ({
  ...(await original<typeof import('../../app/route')>()),
  usePlace: () => '/',
}))

vi.mock('../../app/urlState', async (original) => ({
  ...(await original<typeof import('../../app/urlState')>()),
  useSearch: () => '',
}))

const NOW = Date.parse('2026-12-21T12:10:00Z')

beforeEach(() => {
  vi.useFakeTimers({ now: NOW })
  vi.stubGlobal('location', { pathname: '/', search: '' })
})

afterEach(() => {
  vi.useRealTimers()
  vi.unstubAllGlobals()
})

const counts = (over: Partial<LiveMachine['specs']> = {}): LiveMachine['specs'] => ({
  passed: 0,
  failed: 0,
  not_run: 0,
  running: 0,
  left: 0,
  ...over,
})

const machine = (over: Partial<LiveMachine> = {}): LiveMachine => ({
  key: 'e2e (1)',
  name: 'e2e (1)',
  shard: 1,
  shards: 1,
  specs: counts(),
  planned: null,
  carried: 0,
  failed: 0,
  flaky: 0,
  running: [],
  together: false,
  ended: false,
  reported: false,
  missing: null,
  over: false,
  over_at: null,
  heard_at: NOW,
  from_attempt: 0,
  ...over,
})

const now = (name: string, elapsed_s: number): LiveMachine['running'][number] => ({
  pkg: '',
  name,
  elapsed_s,
  paused: false,
})

const trouble = (over: Partial<LiveTrouble> = {}): LiveTrouble => ({
  key: 'pay',
  title_path: ['Pay', 'by card'],
  project: 'chromium',
  outcome: 'failed',
  duration_ms: 1200,
  retries: 2,
  pictures: null,
  test: null,
  ...over,
})

const spec = (over: Partial<LiveSpec> = {}): LiveSpec => ({
  key: '11 tests/pay.spec.ts',
  spec: 'tests/pay.spec.ts',
  job: 11,
  machine: 'e2e (1)',
  outcome: 'failed',
  duration_ms: 30_000,
  at: NOW - 60_000,
  from_attempt: 0,
  whole: false,
  tests: [trouble()],
  ...over,
})

const totals = (over: Partial<LiveTotals> = {}): LiveTotals => ({
  tests: 0,
  passed: 0,
  failed: 0,
  flaky: 0,
  whole: 0,
  blind: 0,
  unsure: 0,
  ...over,
})

type Drawn = Partial<LiveView> & { over?: boolean; focus?: TestsFocus }

const draw = ({ over = false, focus = {}, ...view }: Drawn = {}): string =>
  renderToStaticMarkup(
    <ConfigProvider value={{ mode: 'server', repos: ['o/r'] }}>
      <LiveSuite
        view={{
          final: false,
          machines: [machine()],
          specs: [],
          totals: totals(),
          hidden: { specs: 0, tests: 0 },
          ...view,
        }}
        over={over}
        route={{ name: 'run', repo: 'o/r', id: 9, attempt: 1 }}
        focus={focus}
        onFocus={() => {}}
      />
    </ConfigProvider>,
  )

const textOf = (html: string): string =>
  html
    .replace(/<[^>]*>/g, ' ')
    .replaceAll('&#x27;', "'")
    .replace(/\s+/g, ' ')

const said = (over: Drawn): string => textOf(draw(over))

const ranOn = (row = ''): string => textOf(row.split('live-opt-where').at(1)?.split('</td>')[0] ?? '')

const rowsIn = (html: string): number => html.split('<tr').length - 2

const panel = (id: string, over: Drawn): string =>
  textOf(
    draw(over)
      .split(/(?=<section id="live-[a-z]+")/)
      .find((part) => part.startsWith(`<section id="${id}"`)) ?? '',
  )

const doing = (over: Partial<LiveMachine>, run = false): string =>
  panel('live-machines', { machines: [machine({ planned: 4, ...over })], over: run })

describe('LiveSuite', () => {
  describe('with the totals of its machines', () => {
    const some = {
      totals: totals({ tests: 10, passed: 7, failed: 2, flaky: 1 }),
      machines: [machine({ planned: 4, specs: counts({ passed: 1, failed: 1, running: 1, left: 1 }) })],
    }

    it('says so far while the run goes and never that it is all', () => {
      expect(panel('live-failed', some)).toMatch(/Failed so far.* 2 of 10 tests/)
      expect(panel('live-flaky', some)).toMatch(/Flaky so far.* 1 passed on a retry/)
      expect(panel('live-passed', some)).toMatch(/Passed so far.* 7 of 10 tests, 70%/)
      expect(panel('live-done', some)).toMatch(/Specs ended so far.* 2 of 4, 1 running /)
    })

    it('says that they came while it ran once the run is over', () => {
      const text = said({ ...some, over: true })
      expect(text).toContain('Failed while it ran')
      expect(text).not.toContain('so far')
    })

    it('counts a spec file that failed as a whole beside the tests', () => {
      const whole = { totals: totals({ tests: 5, passed: 3, failed: 2, whole: 1 }) }
      expect(panel('live-failed', whole)).toMatch(/ 3 2 tests, 1 whole file /)
      expect(panel('live-failed', { totals: totals({ whole: 2 }) })).toMatch(/ 2 2 whole files /)
    })

    it('says that a machine nobody heard from can add more specs', () => {
      const unheard = machine({ key: 'Shard 2', name: 'Shard 2', shard: 2, shards: 2, heard_at: null })
      const heard = machine({ planned: 4, shards: 2, specs: counts({ passed: 1 }) })
      expect(panel('live-done', { machines: [heard, unheard] })).toMatch(/ 1 of 4\+, no spec runs now/)
    })

    it('says how many specs of a run that stopped did not end', () => {
      const stopped = machine({ planned: 6, over: true, specs: counts({ passed: 2, not_run: 1, left: 3 }) })
      expect(panel('live-done', { machines: [stopped], over: true })).toMatch(
        / 2 of 6, 1 not run, 3 not ended/,
      )
    })

    it('counts no spec of a machine that went quiet as one that runs', () => {
      const busy = { planned: 4, specs: counts({ passed: 1, running: 1, left: 2 }) }
      const quiet = machine({ ...busy, key: 'quiet', heard_at: NOW - 240_000 })
      const machines = [machine(busy), quiet]
      expect(panel('live-done', { machines })).toMatch(/ 2 of 8, 1 running /)
      expect(panel('live-machines', { machines })).toContain('1 of 2 at work')
      expect(panel('live-done', { machines: [quiet] })).toMatch(/ 1 of 4, no spec runs now/)
    })

    it('counts no machine whose report is here as one at work', () => {
      const done = machine({ key: 'done', planned: 4, reported: true, specs: counts({ passed: 4 }) })
      const waits = machine({ planned: 4, together: true, specs: counts({ left: 4 }) })
      expect(panel('live-machines', { machines: [done, waits] })).toContain('1 of 2 at work')
      expect(panel('live-machines', { machines: [done] })).toContain('1 machine')
    })

    it('has no total of the specs when a machine does not know its own', () => {
      const text = panel('live-done', { machines: [machine({ specs: counts({ passed: 3 }) })] })
      expect(text).toMatch(/ 3 no spec runs now/)
      expect(text).not.toMatch(/ 3 of /)
    })
  })

  describe('without a figure the data does not have', () => {
    it('says that no test has ended yet, never a share of zero tests', () => {
      for (const id of ['live-failed', 'live-flaky', 'live-passed'])
        expect(panel(id, {})).toContain('no test has ended yet')
      expect(said({})).not.toContain('0%')
    })

    it('has no passed or flaky tests when no spec told its tests', () => {
      const blind = { totals: totals({ blind: 3 }) }
      expect(panel('live-passed', blind)).toContain('Not available')
      expect(panel('live-flaky', blind)).toContain('Not available')
    })

    it('says how many reports cannot tell a flaky test beside those that can', () => {
      const some = totals({ tests: 9, passed: 9 })
      expect(panel('live-flaky', { totals: { ...some, unsure: 1 } })).toMatch(/ 0 1 report does not tell/)
      expect(panel('live-flaky', { totals: { ...some, unsure: 2 } })).toMatch(/ 0 2 reports do not tell/)
      expect(panel('live-flaky', { totals: some })).toMatch(/ 0 none needed a retry/)
    })

    it('has no flaky tests when every report is a JUnit file', () => {
      const junit = { totals: totals({ tests: 4, passed: 4 }), machines: [machine({ flaky: null })] }
      expect(panel('live-flaky', junit)).toContain('Not available: a JUnit file does not tell')
      expect(panel('live-passed', junit)).toContain('of 4 tests, 100%')
    })
  })

  describe('with the specs that ended', () => {
    const passed = spec({ key: 'menu', spec: 'tests/menu.spec.ts', outcome: 'passed', tests: [] })

    it('opens on the files with a failed or flaky test, and shows every one when asked', () => {
      expect(said({ specs: [passed, spec()] })).not.toContain('tests/menu.spec.ts')
      expect(said({ specs: [passed, spec()], focus: { view: 'specs' } })).toContain('tests/menu.spec.ts')
      expect(said({ specs: [passed] })).toContain('tests/menu.spec.ts')
    })

    it('names a failed test before its report is here, without a link to it', () => {
      const html = draw({ specs: [spec()] })
      expect(textOf(html)).toMatch(/Pay › by card chromium, 3 attempts/)
      expect(html).not.toContain('tab=tests&amp;test=')
      expect(html).not.toContain('Has pictures')
    })

    it('opens the test and tells its pictures once the report has it', () => {
      const html = draw({ specs: [spec({ tests: [trouble({ test: 'ab12', pictures: 2 })] })] })
      expect(html).toContain('test=ab12')
      expect(html).toContain('Has pictures')
    })

    it('leads from a file that failed as a whole to the log of its job', () => {
      const html = draw({ specs: [spec({ whole: true, tests: [] })] })
      expect(textOf(html)).toContain('The file failed as a whole')
      expect(html).toMatch(/href="[^"]*job=11[^"]*pane=logs/)
    })

    it('has no time for a spec that an earlier attempt ran, and says which one', () => {
      const text = said({ specs: [spec({ from_attempt: 1, at: null })], focus: { view: 'specs' } })
      expect(text).toContain('tests/pay.spec.ts e2e (1) e2e (1) – attempt 1')
      expect(text).not.toContain('30s')
    })

    it('says where each result ran: its machine for a file, its project and attempts for a test', () => {
      const [, file, test] = draw({ specs: [spec()] })
        .split('<tr>')
        .slice(-3)
      expect(ranOn(file)).toContain('e2e (1)')
      expect(ranOn(test)).toContain('chromium, 3 attempts')
      expect(ranOn(test)).not.toContain('e2e (1)')
    })

    it('never puts more rows in the page than it holds, and counts the rest', () => {
      const many = Array.from({ length: 3000 }, (_, i) =>
        spec({ key: `${i}`, spec: `s${i}.spec.ts`, tests: [trouble({ key: `${i}` })] }),
      )
      const first = draw({ specs: many })
      expect(rowsIn(first)).toBe(100)
      expect(textOf(first)).toContain('Show 100 more of 5,900 rows')
      const crowd = [spec({ tests: Array.from({ length: 900 }, (_, i) => trouble({ key: `${i}` })) })]
      expect(rowsIn(draw({ specs: crowd }))).toBe(100)
    })

    it('says how many results the list leaves out', () => {
      const hidden = { specs: 3, tests: 1 }
      expect(said({ specs: [spec()], hidden })).toContain('1 more failed or flaky test is not listed')
      expect(said({ specs: [spec()], hidden, focus: { view: 'specs' } })).toContain(
        '3 more specs that ended earlier and 1 more failed or flaky test are not listed',
      )
    })
  })

  describe('with nothing to list', () => {
    it('waits while the run goes and says so once it is over', () => {
      expect(said({})).toContain('No spec has ended yet')
      expect(said({ focus: { view: 'causes' } })).toContain('Nothing failed so far')
      expect(said({ over: true })).toContain('No spec ended while it ran')
      expect(said({ over: true, focus: { view: 'causes' } })).toContain('Nothing failed while it ran')
    })
  })

  describe('with what each machine does', () => {
    it('names the spec that runs now, since when, and how many run beside it', () => {
      const running = [now('tests/search.spec.ts', 52), now('tests/menu.spec.ts', 4)]
      const at = { specs: counts({ running: 2, left: 2 }), running, heard_at: NOW - 3000 }
      expect(doing(at)).toMatch(/0 of 4 specs .*search.spec.ts 55s \+1/)
      expect(draw({ machines: [machine({ planned: 4, ...at })] })).toContain(
        'aria-description="tests/search.spec.ts 55s tests/menu.spec.ts 7s"',
      )
    })

    it('says that results may come together when the runner does not tell what it runs', () => {
      expect(doing({ together: true, specs: counts({ left: 4 }) })).toContain(
        'No result yet, they may come all at once',
      )
    })

    it('says when it was last heard once it stopped sending', () => {
      const running = [now('tests/search.spec.ts', 5)]
      const text = doing({ specs: counts({ running: 1, left: 3 }), running, heard_at: NOW - 240_000 })
      expect(text).toContain('Last heard 4 min ago')
      expect(text).not.toContain('search.spec.ts')
    })

    it('waits for the report of a suite that ended, and says when none came', () => {
      const ended = { ended: true, specs: counts({ passed: 4 }) }
      expect(doing(ended)).toContain('Suite ended, no report yet')
      expect(doing({ ...ended, reported: true })).toContain('Its report is here')
      expect(doing({ ...ended, over: true, heard_at: NOW - 600_000 }, true)).toContain(
        'Suite ended, left no report',
      )
    })

    it('says no more than that it ended once the report of the whole run is here', () => {
      const ended = { ended: true, over: true, specs: counts({ passed: 4 }), heard_at: NOW - 600_000 }
      const text = doing({ ...ended, missing: false }, true)
      expect(text).toContain('4 of 4 specs Suite ended')
      expect(text).not.toContain('Suite ended,')
      expect(doing({ ...ended, missing: true }, true)).toContain('Suite ended, left no report')
    })

    it('says that a machine did not run again when its report is from an earlier attempt', () => {
      const kept = { reported: true, heard_at: null, planned: 2, specs: counts({ passed: 2 }) }
      const text = draw({
        machines: [machine(kept), machine({ ...kept, key: 'b', carried: 2, from_attempt: 1 })],
      })
      expect(text).toContain('Its report is here')
      expect(text).toContain('From attempt 1')
      expect(text).toContain('2 earlier')
    })

    it('lists a bounded number of machines and counts the rest', () => {
      const machines = Array.from({ length: 1000 }, (_, i) => machine({ key: `${i}`, name: `m${i}` }))
      const html = draw({ machines })
      expect(html.split('class="live-machine"').length - 1).toBe(200)
      expect(textOf(html)).toContain('800 more machines are not listed')
    })

    it('says that a job ended before its suite', () => {
      expect(doing({ over: true, specs: counts({ passed: 1, left: 3 }) }, true)).toContain(
        'Job ended before its suite',
      )
    })

    it('has no count for a shard nobody heard from', () => {
      const unheard = { name: 'Shard 2', shard: 2, shards: 3, heard_at: null, planned: null }
      expect(doing(unheard)).toMatch(/Shard 2 of 3 – Not heard from yet/)
      expect(doing(unheard, true)).toContain('Never heard from')
    })
  })
})
