import { describe, expect, it } from 'vite-plus/test'
import { readRunTests } from '../livetests/types'
import { GRACE_MS, isDue, liveView, SILENT_MS, stateOf, suitesOf, type LiveMachine } from './liveView'
import type { MachineReport, UnsentSpec } from './machines'
import { e2eRun, e2eTest, totals } from './testData'
import type { E2ETest } from './types'

const NOW = Date.parse('2026-12-21T12:10:00Z')
const at = (minute: number): string =>
  new Date(Date.parse('2026-12-21T12:00:00Z') + minute * 60_000).toISOString()

const spec = (pkg: string, outcome: string, minute: number, over = {}) => ({
  seq: minute + 1,
  pkg,
  outcome,
  duration_s: 30,
  at: at(minute),
  ...over,
})

const bad = (name: string, title: string[], minute: number, over = {}) => ({
  spec: name,
  title,
  outcome: 'failed',
  at: at(minute),
  ...over,
})

const suite = (over = {}) => ({
  shard: 1,
  shards: 2,
  specs: 2,
  tests: { tests: 6, passed: 5, failed: 1, flaky: 0 },
  ...over,
})

const job = (job_id: number, over = {}) => ({
  job_id,
  seq: 4,
  runner: 'playwright',
  done: 2,
  total: 4,
  failed: 1,
  running: [{ name: 'tests/search.spec.ts', elapsed_s: 5 }],
  finished: [spec('tests/cart.spec.ts', 'pass', 1), spec('tests/pay.spec.ts', 'fail', 2)],
  suite: suite({ trouble: [bad('tests/pay.spec.ts', ['Pay', 'by card'], 2)] }),
  ...over,
})

const named = (over: { name?: string; status?: 'completed'; completed_at?: string } = {}) =>
  [1, 2, 10].map((id) => Object.assign({ id, name: `e2e (${id})`, status: 'in_progress' as const }, over))

const machine = (over: Partial<MachineReport> = {}): MachineReport => ({
  framework: 'playwright',
  machine: 'blob-1',
  shard: 1,
  projects: ['chromium'],
  specs: 2,
  totals: totals({ tests: 6, passed: 5, failed: 1 }),
  jobs: [{ job_id: 1, specs: 2, totals: totals({ tests: 6, passed: 5, failed: 1 }) }],
  unsent: null,
  trouble: [{ test: 'pay', at: at(2) }],
  from_attempt: 0,
  ...over,
})

const unsent = (name: string, over: Partial<UnsentSpec> = {}): UnsentSpec => ({
  spec: name,
  outcome: 'passed',
  duration_ms: 4000,
  at: at(4),
  from_attempt: 0,
  ...over,
})

const pay = (over: Partial<E2ETest> = {}) =>
  e2eTest({
    id: 'pay',
    spec: 'tests/pay.spec.ts',
    title_path: ['Pay', 'by card'],
    outcome: 'failed',
    ...over,
  })

const view = (jobs: object[], machines: MachineReport[] = [], tests: E2ETest[] = [pay()], over = {}) =>
  liveView({
    suites: suitesOf(readRunTests({ jobs }, NOW).jobs),
    report: { runs: machines.length ? [e2eRun({ tests })] : [], machines },
    jobs: named(),
    attempt: 1,
    over: false,
    ...over,
  })

describe('liveView', () => {
  it('leaves a job without a browser suite out', () => {
    expect(view([{ job_id: 7, runner: 'go test', done: 3 }]).machines).toEqual([])
  })

  it('puts the machines in the order of their names, each with its own specs', () => {
    const { machines } = view([job(10, { suite: suite({ shard: 2 }) }), job(2)])
    expect(machines.map((m) => m.name)).toEqual(['e2e (2)', 'e2e (10)'])
    expect(machines[0]).toMatchObject({
      planned: 4,
      specs: { passed: 1, failed: 1, not_run: 0, running: 1, left: 1 },
      failed: 1,
      flaky: 0,
      reported: false,
      heard_at: NOW,
    })
  })

  it('adds up what every machine sent so far', () => {
    const second = suite({ shard: 2, tests: { tests: 4, passed: 2, flaky: 1, skipped: 1 } })
    expect(view([job(1), job(2, { suite: second })]).totals).toEqual({
      tests: 10,
      passed: 7,
      failed: 1,
      flaky: 1,
      whole: 0,
      blind: 0,
      unsure: 0,
    })
  })

  it('lists the specs newest first with their failed and flaky tests, over every machine', () => {
    const flaky = bad('tests/menu.spec.ts', ['Menu', 'opens'], 3, {
      outcome: 'flaky',
      retries: 1,
      duration_ms: 900,
    })
    const { specs } = view([
      job(1),
      job(2, {
        finished: [spec('tests/menu.spec.ts', 'pass', 3)],
        suite: suite({ shard: 2, trouble: [flaky] }),
      }),
    ])
    expect(specs.map((s) => [s.spec, s.machine, s.outcome])).toEqual([
      ['tests/menu.spec.ts', 'e2e (2)', 'flaky'],
      ['tests/pay.spec.ts', 'e2e (1)', 'failed'],
      ['tests/cart.spec.ts', 'e2e (1)', 'passed'],
    ])
    expect(specs[0]?.tests).toMatchObject([
      { title_path: ['Menu', 'opens'], retries: 1, duration_ms: 900, test: null },
    ])
    expect(specs[1]).toMatchObject({ at: Date.parse(at(2)), duration_ms: 30_000 })
  })

  it('keeps the last result of a spec that ran again', () => {
    const { specs } = view([
      job(1, {
        finished: [spec('a.spec.ts', 'fail', 1), spec('b.spec.ts', 'pass', 2), spec('a.spec.ts', 'pass', 3)],
        suite: suite(),
      }),
    ])
    expect(specs.map((s) => [s.spec, s.outcome])).toEqual([
      ['a.spec.ts', 'passed'],
      ['b.spec.ts', 'passed'],
    ])
  })

  describe('when the report of a machine arrives', () => {
    const { machines, specs, totals: sums } = view([job(1)], [machine()])

    it('counts each test once', () => {
      expect(sums).toMatchObject({ tests: 6, passed: 5, failed: 1, flaky: 0 })
      expect(machines).toHaveLength(2)
      expect(machines[0]).toMatchObject({ name: 'e2e (1)', reported: true, failed: 1 })
    })

    it('tells its pictures only then, never that it has none', () => {
      const [before] = view([job(1)]).specs
      const [after] = view([job(1)], [machine()], [pay({ pictures: 2 })]).specs
      expect(before?.tests.map((t) => t.pictures)).toEqual([null])
      expect(after?.tests.map((t) => t.pictures)).toEqual([2])
    })

    it('keeps the row in its place and opens the test of the report', () => {
      const before = view([job(1)]).specs
      expect(specs.map((s) => [s.key, s.at])).toEqual(before.map((s) => [s.key, s.at]))
      expect(specs[0]?.tests).toMatchObject([
        { test: 'pay', title_path: ['Pay', 'by card'], project: 'chromium' },
      ])
    })
  })

  describe('when a report has more than its job sent', () => {
    const more = {
      specs: 2,
      totals: totals({ tests: 5, passed: 4, failed: 1 }),
      list: [unsent('tests/search.spec.ts'), unsent('tests/tax.spec.ts', { outcome: 'failed', at: at(3) })],
    }
    const tax = e2eTest({ id: 'tax', spec: 'tests/tax.spec.ts', title_path: ['Tax'], outcome: 'failed' })
    const whole = machine({
      specs: 4,
      totals: totals({ tests: 11, passed: 9, failed: 2 }),
      unsent: more,
      trouble: [
        { test: 'tax', at: at(3) },
        { test: 'pay', at: at(2) },
      ],
    })
    const { machines, specs, totals: sums, hidden } = view([job(1)], [whole], [pay(), tax])

    it('counts and lists what never came, each result once', () => {
      expect(sums).toMatchObject({ tests: 11, passed: 9, failed: 2 })
      expect(specs.map((s) => [s.spec, s.outcome, s.tests.map((t) => t.test)])).toEqual([
        ['tests/search.spec.ts', 'passed', []],
        ['tests/tax.spec.ts', 'failed', ['tax']],
        ['tests/pay.spec.ts', 'failed', ['pay']],
        ['tests/cart.spec.ts', 'passed', []],
      ])
      expect(specs[0]).toMatchObject({ machine: 'e2e (1)', duration_ms: 4000, at: Date.parse(at(4)) })
      expect(hidden).toEqual({ specs: 0, tests: 0 })
    })

    it('knows that the spec its job was last heard running has ended', () => {
      expect(machines[0]).toMatchObject({
        reported: true,
        planned: 4,
        specs: { passed: 2, failed: 2, not_run: 0, running: 0, left: 0 },
        running: [],
        failed: 2,
      })
      expect(machines.map((m) => stateOf(m, NOW + SILENT_MS * 9))).toEqual(['reported', 'unheard'])
    })

    it('still shows the spec of a suite that the report is not about', () => {
      const next = job(1, { running: [{ name: 'api/health.spec.ts', elapsed_s: 5 }] })
      const [first] = view([next], [whole], [pay(), tax]).machines
      expect(first).toMatchObject({ specs: { running: 1 }, running: [{ name: 'api/health.spec.ts' }] })
      expect(first && stateOf(first, NOW)).toBe('running')
    })

    describe('and its job sends the rest after all', () => {
      const search = spec('tests/search.spec.ts', 'pass', 4)
      const caught = (...rest: object[]) =>
        job(1, {
          done: 2 + rest.length,
          running: [],
          finished: [spec('tests/cart.spec.ts', 'pass', 1), spec('tests/pay.spec.ts', 'fail', 2), ...rest],
          suite: suite({
            specs: 2 + rest.length,
            tests: { tests: 6 + rest.length, passed: 5 + rest.length, failed: 1 },
            trouble: [bad('tests/pay.spec.ts', ['Pay', 'by card'], 2)],
          }),
        })

      it('counts each result once, before the report is read again', () => {
        const seen = view([caught(search)], [whole], [pay(), tax])
        expect(seen.totals).toMatchObject({ tests: 11, passed: 9, failed: 2 })
        expect(seen.specs.map((s) => s.spec)).toEqual([
          'tests/search.spec.ts',
          'tests/tax.spec.ts',
          'tests/pay.spec.ts',
          'tests/cart.spec.ts',
        ])
        expect(seen.machines[0]).toMatchObject({
          reported: true,
          planned: 4,
          specs: { passed: 2, failed: 2, running: 0, left: 0 },
        })
        expect(seen.hidden).toEqual({ specs: 0, tests: 0 })
      })

      it('adds no result of the report to a suite that went on without it', () => {
        const next = spec('api/health.spec.ts', 'pass', 5)
        const seen = view([caught(search, next)], [whole], [pay(), tax])
        expect(seen.totals).toMatchObject({ tests: 8, passed: 7, failed: 1 })
        expect(seen.machines[0]).toMatchObject({ reported: false, specs: { passed: 3, failed: 2 } })
      })
    })

    it('counts those its list leaves out', () => {
      const many = machine({ ...whole, unsent: { ...more, specs: 9 } })
      const seen = view([job(1, { total: 30 })], [many], [pay(), tax])
      expect(seen.machines[0]).toMatchObject({ planned: 30, specs: { passed: 9, failed: 2, left: 19 } })
      expect(seen.hidden.specs).toBe(7)
    })

    it('gives them a row of their own when several jobs share the report', () => {
      const shared = machine({
        ...whole,
        machine: 'all-shards',
        jobs: [1, 2].map((job_id) => ({ job_id, specs: 1, totals: totals({ tests: 3, passed: 2 }) })),
      })
      const second = job(2, { suite: suite({ shard: 2 }), finished: [], running: [] })
      const seen = view([job(1), second], [shared], [pay(), tax])
      expect(seen.machines.at(-1)).toMatchObject({
        name: 'all-shards',
        planned: 2,
        specs: { passed: 1, failed: 1 },
        failed: 1,
      })
      expect(seen.specs.filter((s) => s.machine === 'all-shards').map((s) => s.spec)).toEqual([
        'tests/search.spec.ts',
        'tests/tax.spec.ts',
      ])
    })
  })

  it('matches a spec that the report names from another folder', () => {
    const { specs } = view([job(1)], [machine()], [pay({ spec: 'pay.spec.ts' })])
    expect(specs.map((s) => [s.spec, s.tests.length])).toEqual([
      ['tests/pay.spec.ts', 1],
      ['tests/cart.spec.ts', 0],
    ])
  })

  it('believes the report when it names a test in another way', () => {
    const { specs, totals: sums } = view(
      [job(1)],
      [machine()],
      [pay({ title_path: ['pay.spec.ts', 'by card'] })],
    )
    expect(specs.flatMap((s) => s.tests.map((t) => t.test))).toEqual(['pay'])
    expect(sums.failed).toBe(1)
  })

  it('believes the report when it judges a test in another way', () => {
    const live = suite({ tests: { tests: 6, passed: 4, failed: 2 } })
    const told = totals({ tests: 6, passed: 4, failed: 1, flaky: 1 })
    const { totals: sums } = view(
      [job(1, { suite: live })],
      [machine({ totals: told, jobs: [{ job_id: 1, specs: 2, totals: told }] })],
    )
    expect(sums).toMatchObject({ tests: 6, passed: 4, failed: 1, flaky: 1 })
  })

  it('adds the suite a job still runs to the one whose report arrived', () => {
    const both = suite({
      specs: 5,
      tests: { tests: 20, passed: 17, failed: 3 },
      trouble: [bad('tests/pay.spec.ts', ['Pay', 'by card'], 2), bad('api/a.spec.ts', ['A'], 5)],
    })
    const { machines, specs, totals: sums } = view([job(1, { suite: both, finished: [] })], [machine()])
    expect(sums).toMatchObject({ tests: 20, passed: 17, failed: 3 })
    expect(machines[0]?.reported).toBe(false)
    expect(specs.flatMap((s) => s.tests.map((t) => t.test))).toEqual([null, 'pay'])
  })

  it('shows a test whose name the sampler numbered once, also before every report is here', () => {
    const both = suite({
      specs: 5,
      tests: { tests: 20, passed: 19, failed: 1 },
      trouble: [bad('tests/pay.spec.ts', ['Pay', 'by card #2'], 2)],
    })
    const { specs } = view([job(1, { suite: both, finished: [] })], [machine()])
    expect(specs.flatMap((s) => s.tests.map((t) => t.test))).toEqual(['pay'])
  })

  it('counts the specs an earlier attempt ran beside the report of this one', () => {
    const rerun = suite({
      carried: 3,
      specs: 5,
      tests: { tests: 16, passed: 15, failed: 1 },
      trouble: [bad('tests/pay.spec.ts', ['Pay', 'by card'], 2)],
    })
    const { machines, totals: sums } = view([job(1, { suite: rerun })], [machine()], [pay()], { attempt: 2 })
    expect(sums).toMatchObject({ tests: 16, passed: 15, failed: 1 })
    expect(machines).toMatchObject([{ reported: true, carried: 3 }])
  })

  it('believes a report that also has the specs an earlier attempt ran', () => {
    const rerun = job(1, {
      done: 3,
      total: 3,
      running: [],
      finished: [
        spec('tests/cart.spec.ts', 'pass', 1, { from_attempt: 1 }),
        spec('tests/menu.spec.ts', 'pass', 1, { from_attempt: 1 }),
        spec('tests/crash.spec.ts', 'fail', 3),
      ],
      suite: suite({
        carried: 2,
        specs_only: 1,
        tests: { tests: 5, passed: 5 },
        trouble: [bad('tests/crash.spec.ts', [], 3)],
      }),
    })
    const whole = totals({ tests: 6, passed: 5, failed: 1 })
    const { machines, totals: sums } = view(
      [rerun],
      [
        machine({
          specs: 3,
          totals: whole,
          jobs: [{ job_id: 1, specs: 3, totals: whole }],
          trouble: [{ test: 'crash', at: at(3) }],
        }),
      ],
      [
        e2eTest({
          id: 'crash',
          spec: 'tests/crash.spec.ts',
          title_path: ['tests/crash.spec.ts'],
          outcome: 'failed',
        }),
      ],
      { attempt: 2 },
    )
    expect(sums).toMatchObject({ tests: 6, passed: 5, failed: 1, whole: 0, blind: 0 })
    expect(machines).toMatchObject([{ reported: true, carried: 2, failed: 1 }])
  })

  it('keeps a machine that was stopped before its first spec, with all of them left', () => {
    const stopped = job(1, {
      done: 0,
      total: 14,
      failed: 0,
      running: [],
      finished: [],
      suite: { shard: 1, shards: 1, together: true, specs: 0, tests: { tests: 0, flaky: 0, not_run: 0 } },
    })
    const {
      machines,
      specs,
      totals: sums,
    } = view([stopped], [], [], {
      jobs: named({ status: 'completed', completed_at: at(10) }),
    })
    expect(machines).toMatchObject([
      { over: true, planned: 14, reported: false, specs: { running: 0, left: 14 } },
    ])
    expect(machines.map((m) => stateOf(m, NOW))).toEqual(['lost'])
    expect([specs, sums.tests]).toEqual([[], 0])
  })

  it('tells flaky tests by what came live when the report is a JUnit file', () => {
    const live = suite({
      tests: { tests: 6, passed: 4, failed: 1, flaky: 1 },
      trouble: [
        bad('tests/pay.spec.ts', ['Pay', 'by card'], 2),
        bad('tests/cart.spec.ts', ['Cart'], 1, { outcome: 'flaky' }),
      ],
    })
    const junit = totals({ tests: 6, passed: 5, failed: 1, flaky: null, not_run: null })
    const {
      specs,
      totals: sums,
      hidden,
    } = view(
      [job(1, { suite: live })],
      [machine({ totals: junit, jobs: [{ job_id: 1, specs: 2, totals: junit }] })],
    )
    expect(sums).toMatchObject({ tests: 6, passed: 4, failed: 1, flaky: 1, unsure: 0 })
    expect(specs.map((s) => s.outcome)).toEqual(['failed', 'flaky'])
    expect(hidden.tests).toBe(0)
  })

  describe('with a spec file that failed as a whole', () => {
    const crash = job(1, {
      finished: [spec('tests/crash.spec.ts', 'fail', 3)],
      suite: suite({
        specs: 1,
        specs_only: 1,
        tests: { tests: 5, passed: 4, failed: 1 },
        trouble: [bad('tests/crash.spec.ts', [], 3), bad('tests/pay.spec.ts', ['Pay', 'by card'], 2)],
      }),
    })

    it('counts it apart from the tests', () => {
      const { machines, specs, totals: sums } = view([crash])
      expect(sums).toMatchObject({ tests: 5, failed: 1, whole: 1, blind: 1 })
      expect(machines[0]?.failed).toBe(2)
      expect(specs[0]).toMatchObject({ spec: 'tests/crash.spec.ts', whole: true, tests: [] })
    })

    it('counts it once when the report lists it as a test', () => {
      const listed = totals({ tests: 6, passed: 4, failed: 2 })
      const { specs, totals: sums } = view(
        [crash],
        [
          machine({
            totals: listed,
            jobs: [{ job_id: 1, specs: 2, totals: listed }],
            trouble: [
              { test: 'crash', at: at(3) },
              { test: 'pay', at: at(2) },
            ],
          }),
        ],
        [pay(), pay({ id: 'crash', spec: 'tests/crash.spec.ts', title_path: ['tests/crash.spec.ts'] })],
      )
      expect(sums).toMatchObject({ tests: 6, failed: 2, whole: 0, blind: 0 })
      expect(specs.map((s) => s.tests.map((t) => t.test))).toEqual([['crash'], ['pay']])
    })

    it('counts it beside the tests that failed after the report was written', () => {
      const listed = totals({ tests: 1, failed: 1 })
      const { totals: sums } = view(
        [crash],
        [
          machine({
            totals: listed,
            jobs: [{ job_id: 1, specs: 1, totals: listed }],
            trouble: [{ test: 'crash', at: at(3) }],
          }),
        ],
        [pay({ id: 'crash', spec: 'tests/crash.spec.ts', title_path: ['tests/crash.spec.ts'] })],
      )
      expect(sums).toMatchObject({ failed: 2, whole: 0 })
    })

    it('still says so when the report does not know it', () => {
      const { specs, totals: sums } = view([crash], [machine()])
      expect(sums).toMatchObject({ tests: 6, failed: 1, whole: 1 })
      expect(specs[0]).toMatchObject({ outcome: 'failed', whole: true })
    })
  })

  it('says how many specs ended without a list of tests', () => {
    const blind = suite({ specs: 0, specs_only: 2, tests: {} })
    expect(view([job(1, { suite: blind })]).totals).toMatchObject({ tests: 0, blind: 2 })
  })

  it('gives a machine without a sampler a row from its report', () => {
    const told = totals({ tests: 3, passed: 2, failed: 1, flaky: null })
    const alone = machine({
      machine: 'blob-2',
      shard: 2,
      jobs: [],
      totals: told,
      unsent: { specs: 2, totals: told, list: [unsent('tests/menu.spec.ts')] },
    })
    const { machines, specs, totals: sums } = view([job(1)], [alone])
    expect(machines).toMatchObject([
      { name: 'e2e (1)', reported: false },
      { name: 'blob-2', reported: true, heard_at: null, specs: { passed: 1, failed: 1 }, flaky: null },
    ])
    expect(sums).toMatchObject({ tests: 9, failed: 2, unsure: 1 })
    expect(specs.filter((s) => s.machine === 'blob-2').map((s) => [s.spec, s.tests[0]?.test])).toEqual([
      ['tests/menu.spec.ts', undefined],
      ['tests/pay.spec.ts', 'pay'],
    ])
  })

  it('says which attempt a machine that did not run again is from, and counts its specs as earlier ones', () => {
    const told = totals({ tests: 5, passed: 5 })
    const kept = machine({
      machine: 'blob-2',
      shard: 2,
      jobs: [],
      totals: told,
      unsent: { specs: 2, totals: told, list: [unsent('tests/menu.spec.ts', { from_attempt: 1 })] },
      trouble: [],
      from_attempt: 1,
    })
    const { machines, specs, totals: sums } = view([job(1)], [kept], [], { attempt: 2 })
    expect(machines).toMatchObject([
      { name: 'e2e (1)', from_attempt: 0, carried: 0 },
      { name: 'blob-2', from_attempt: 1, carried: 2, reported: true },
    ])
    expect(specs.find((s) => s.spec === 'tests/menu.spec.ts')?.from_attempt).toBe(1)
    expect(sums.passed).toBe(view([job(1)], [], [], { attempt: 2 }).totals.passed + 5)
  })

  describe('with shards that nobody heard from', () => {
    it('gives each one a row', () => {
      const { machines } = view([job(1, { suite: suite({ shards: 3 }) })], [machine({ shard: 3, jobs: [] })])
      expect(machines.map((m) => m.name)).toEqual(['e2e (1)', 'blob-1', 'Shard 2'])
      expect(machines[2]).toMatchObject({ planned: null, heard_at: null, reported: false })
    })

    it('names none when a rerun starts only some of them', () => {
      expect(view([job(1)], [], [], { attempt: 2 }).machines).toHaveLength(1)
    })

    it('names none when the jobs do not agree on how many there are', () => {
      expect(view([job(1), job(2, { suite: suite({ shards: 9 }) })]).machines).toHaveLength(2)
    })
  })

  it('tells jobs of one name apart by their shard, else by their order', () => {
    const jobs = named({ name: 'e2e' })
    const of = (...shards: number[]) =>
      view(
        shards.map((shard, i) => job([1, 2, 10][i] ?? 0, { suite: suite({ shard, shards: 0 }) })),
        [],
        [],
        { jobs },
      ).machines.map((m) => m.name)
    expect(of(1, 2)).toEqual(['e2e, shard 1', 'e2e, shard 2'])
    expect(of(0, 0)).toEqual(['e2e #1', 'e2e #2'])
    expect(of(1, 1)).toEqual(['e2e, shard 1 #1', 'e2e, shard 1 #2'])
  })

  describe('once the report of the whole run is here', () => {
    const card = bad('tests/pay.spec.ts', ['Pay', 'by card'], 2)
    const tax = bad('tests/tax.spec.ts', ['Tax'], 3)
    const suites = suitesOf(
      readRunTests(
        {
          jobs: [
            job(1, { done: 4, running: [], suite: suite({ ended: true, trouble: [card] }) }),
            job(2, { done: 4, running: [], suite: suite({ ended: true, shard: 2, trouble: [tax] }) }),
          ],
        },
        NOW,
      ).jobs,
    )
    const over = (runs: ReturnType<typeof e2eRun>[], machines?: MachineReport[]) =>
      liveView({
        suites,
        report: { runs, ...(machines ? { machines } : {}) },
        jobs: named({ status: 'completed', completed_at: at(10) }),
        attempt: 1,
        over: true,
      })
    const statesIn = (seen: ReturnType<typeof over>) => seen.machines.map((m) => stateOf(m, NOW))
    const last = e2eRun({
      tests: [pay({ pictures: 2, duration_ms: 1, outcome: 'flaky' })],
      shards: { total: 2, reported: [1], missing: [2] },
    })

    it('opens the tests it has, and leaves every result as it came', () => {
      const { final, specs, totals: sums } = over([last])
      expect(final).toBe(true)
      expect(specs.flatMap((s) => s.tests)).toMatchObject([
        { title_path: ['Tax'], test: null, pictures: null, outcome: 'failed' },
        { title_path: ['Pay', 'by card'], test: 'pay', pictures: 2, outcome: 'failed', duration_ms: null },
      ])
      expect(sums).toMatchObject({ tests: 12, failed: 2 })
    })

    it('names the machine it lacks, and no longer says that a report is due', () => {
      expect(statesIn(over([last]))).toEqual(['closed', 'unreported'])
      expect(statesIn(over([e2eRun()]))).toEqual(['closed', 'closed'])
    })

    it('knows at once that nothing reported', () => {
      expect(statesIn(over([]))).toEqual(['unreported', 'unreported'])
    })

    it('still waits while only some reports were read', () => {
      const seen = over([last], [])
      expect(seen.final).toBe(false)
      expect(statesIn(seen)).toEqual(['ended', 'ended'])
    })
  })

  it('shows no spec at work once the job or the run is over', () => {
    const jobs = named({ status: 'completed', completed_at: at(9) })
    for (const over of [{ jobs }, { over: true }])
      expect(view([job(1)], [], [], over).machines[0]).toMatchObject({
        over: true,
        running: [],
        specs: { running: 0, left: 2 },
      })
  })

  it('says how many results the lists leave out', () => {
    const many = suite({
      specs: 700,
      tests: { tests: 900, passed: 700, failed: 200 },
      trouble_more: 199,
      trouble: [bad('tests/pay.spec.ts', ['Pay', 'by card'], 2)],
    })
    expect(view([job(1, { suite: many })]).hidden).toEqual({ specs: 698, tests: 199 })
    expect(view([job(1)]).hidden).toEqual({ specs: 0, tests: 0 })
  })
})

describe('stateOf', () => {
  const base: LiveMachine = {
    key: '1',
    name: 'e2e',
    shard: 0,
    shards: 0,
    heard_at: NOW,
    ended: false,
    together: false,
    over: false,
    over_at: null,
    reported: false,
    missing: null,
    planned: 4,
    specs: { passed: 1, failed: 0, not_run: 0, running: 0, left: 3 },
    carried: 0,
    running: [],
    failed: 0,
    flaky: 0,
    from_attempt: 0,
  }
  const busy = { ...base.specs, running: 1 }
  const late = NOW + SILENT_MS + 1

  it.each([
    ['a spec that runs', { specs: busy }, NOW, 'running'],
    ['a pause between two specs', {}, NOW, 'between'],
    ['a runner that tells its results together', { together: true }, NOW, 'together'],
    ['a sampler that went quiet', { specs: busy }, late, 'silent'],
    ['a suite that ended', { ended: true }, late, 'ended'],
    ['a report that arrived', { ended: true, reported: true }, late, 'reported'],
    ['a report of an earlier suite while the next one runs', { reported: true, specs: busy }, NOW, 'running'],
    ['a report without a sampler', { heard_at: null, reported: true }, NOW, 'reported'],
    ['a shard nobody heard from', { heard_at: null }, NOW, 'unheard'],
    ['a job that is over before its suite', { over: true, over_at: NOW }, late, 'lost'],
    [
      'a suite that did every spec and whose last word was lost',
      { over: true, over_at: NOW, specs: { ...base.specs, passed: 4, left: 0 } },
      NOW,
      'ended',
    ],
    [
      'a job that is over and never said how many specs it had',
      { over: true, over_at: NOW, planned: null, specs: { ...base.specs, left: 0 } },
      NOW,
      'lost',
    ],
    ['a sampler that went quiet long before its job ended', { over: true, over_at: late }, late, 'silent'],
    [
      'a suite that ended and left no report',
      { ended: true, over: true, over_at: NOW },
      NOW + GRACE_MS + 1,
      'unreported',
    ],
  ] as const)('tells %s', (_, over, now, state) => {
    expect(stateOf({ ...base, ...over }, now)).toBe(state)
  })
})

const due = (ended: boolean, reports: MachineReport[], now: number, over = false) => {
  const [sent] = suitesOf(readRunTests({ jobs: [job(1, { suite: suite({ ended }) })] }, NOW).jobs)
  const [info] = named(over ? { status: 'completed', completed_at: at(10) } : {})
  return sent && isDue(sent, info, reports, now)
}

describe('isDue', () => {
  it('asks for no report while the suite runs', () => {
    expect(due(false, [], NOW)).toBe(false)
  })

  it('waits for it from the end of the suite until some time after the job ended', () => {
    expect(due(true, [], NOW + GRACE_MS * 9)).toBe(true)
    expect(due(false, [], NOW + GRACE_MS, true)).toBe(true)
    expect(due(true, [], NOW + GRACE_MS + 1, true)).toBe(false)
  })

  it('stops once the report is here', () => {
    expect(due(true, [machine()], NOW)).toBe(false)
  })
})
