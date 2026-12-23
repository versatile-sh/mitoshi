import { describe, expect, it } from 'vite-plus/test'
import fleetFile from '../../../public/demo/e2e.json'
import errorsFile from '../../../public/demo/e2e/errors.json'
import specsFile from '../../../public/demo/e2e/specs.json'
import suitesFile from '../../../public/demo/e2e/suites.json'
import failingFile from '../../../public/demo/e2e/tests-failing.json'
import flakyFile from '../../../public/demo/e2e/tests-flaky.json'
import slowestFile from '../../../public/demo/e2e/tests-slowest.json'
import shopFleetFile from '../../../public/demo/fleet/web-shop/e2e.json'
import shopTestsFile from '../../../public/demo/fleet/web-shop/e2e/tests.json'
import { narrowErrors, narrowFleet, narrowSpecs, narrowSuites, narrowTests, pageOfFleet } from './demoFilter'
import { isAside } from './derive'
import { readErrors } from './errorStats'
import { readFleet, readSpecs, readSuites, readTests } from './read'

const REPO = 'versatile-sh/vtc'
const fleet = readFleet(fleetFile)
const flaky = readTests(flakyFile)

const SHOP = 'versatile-sh/web-shop'
const shopFleet = readFleet(shopFleetFile)
const shopTests = readTests(shopTestsFile)

describe('the sample data narrowed in the browser', () => {
  it('counts what the server counted when nothing narrows it', () => {
    expect(narrowFleet(fleet, { repo: '' })).toEqual(fleet)
    expect(narrowSuites(readSuites(suitesFile), { repo: '' }, fleet)).toEqual(readSuites(suitesFile))
  })

  it('keeps the runs that have every chosen fact, and offers the facts of all of them', () => {
    const by = { repo: REPO, framework: 'go', branch: 'main', os: 'linux' }
    const { runs, run_count, facets, trend, coverage } = narrowFleet(fleet, by)
    expect(run_count).toBeGreaterThan(0)
    expect(runs.every((r) => r.repo === REPO && r.framework === 'go' && r.branch === 'main')).toBe(true)
    expect(coverage).toMatchObject({ repos: 1, runs: run_count })
    expect(trend.reduce((sum, d) => sum + d.runs, 0)).toBe(run_count)
    expect(facets.frameworks).toEqual(['go', 'playwright', 'pytest', 'vitest'])
    expect(facets.branches.length).toBeGreaterThan(1)
  })

  it('follows two given dates and not a span back from now, which would leave nothing', () => {
    const day = { since: '2026-12-10T00:00:00.000Z', until: '2026-12-11T00:00:00.000Z' }
    expect(narrowFleet(fleet, { repo: '', ...day }).trend.map((d) => d.day)).toEqual(['2026-12-10'])
    expect(narrowFleet(fleet, { repo: '', since: '24h' }).run_count).toBe(fleet.run_count)
  })

  it('keeps the bands of the flaky tests while one of them is open', () => {
    const often = narrowTests(flaky, { repo: '', severity: 'often' }, fleet)
    expect(often.tests.every((t) => t.severity === 'often')).toBe(true)
    expect(often.total).toBe(flaky.severity?.often)
    expect(often.severity).toEqual(flaky.severity)
  })

  it('looks for a text in the file and in the title, whatever its case', () => {
    const [first] = flaky.tests
    const title = first?.title_path.at(-1)?.toUpperCase() ?? ''
    const found = narrowTests(flaky, { repo: '', q: title }, fleet)
    expect(found.tests.map((t) => t.id)).toContain(first?.id)
    expect(narrowTests(flaky, { repo: '', q: 'no such test' }, fleet)).toMatchObject({ tests: [], total: 0 })
  })

  it('says over how many runs a narrowed ranking stands', () => {
    const by = { repo: REPO, framework: 'go' }
    const runs = narrowFleet(fleet, by).run_count
    const specs = narrowSpecs(readSpecs(specsFile), by, fleet)
    const errors = narrowErrors(readErrors(errorsFile), by, fleet)
    expect(specs.specs.every((s) => s.framework === 'go' && s.repo === REPO)).toBe(true)
    expect(errors.errors.every((e) => e.frameworks.includes('go'))).toBe(true)
    expect([specs.coverage.runs, errors.coverage.runs]).toEqual([runs, runs])
    expect(errors.failures).toBe(errors.errors.reduce((sum, e) => sum + e.count, 0))
  })
})

describe('a page of the sample data', () => {
  it('holds as many rows as were asked for and says where the next one begins', () => {
    const rows = shopTests.tests
    const first = narrowTests(shopTests, { repo: SHOP, limit: 50 }, shopFleet)
    expect(first).toMatchObject({ tests: rows.slice(0, 50), total: rows.length, next: '50' })
    const second = narrowTests(shopTests, { repo: SHOP, limit: 50, cursor: first.next }, shopFleet)
    expect(second).toMatchObject({ tests: rows.slice(50, 100), total: rows.length, next: '100' })
  })

  it('is the last one when no row follows', () => {
    const cursor = String(shopTests.tests.length - 4)
    const last = narrowTests(shopTests, { repo: SHOP, limit: 50, cursor }, shopFleet)
    expect(last).toMatchObject({ tests: shopTests.tests.slice(-4), next: '' })
    const exact = narrowTests(shopTests, { repo: SHOP, limit: 4, cursor }, shopFleet)
    expect(exact.next).toBe('')
  })

  it('keeps the figures of all runs beside a page of them', () => {
    const all = narrowFleet(shopFleet, { repo: SHOP })
    const page = pageOfFleet(shopFleet, { repo: SHOP, limit: 50, cursor: '50' })
    expect(page).toEqual({ ...all, runs: all.runs.slice(50, 100), next: '100' })
  })
})

describe('the order of the tests', () => {
  it('is that of the slowest ones when they are asked for, as the server gives it', () => {
    const slowest = readTests(slowestFile)
    const mixed = { ...slowest, tests: slowest.tests.toReversed() }
    const times = (list: typeof slowest) => list.tests.map((t) => t.p95_ms ?? 0)
    expect(times(narrowTests(mixed, { repo: '', sort: 'slowest' }, fleet))).toEqual(times(slowest))
  })

  it('leaves out a test without a time where the slowest are asked for', () => {
    const { tests, ...rest } = readTests(slowestFile)
    const [timed, other] = tests
    if (!timed || !other) throw new Error('the sample has two tests with a time')
    const list = { ...rest, tests: [{ ...other, p95_ms: null }, timed] }
    expect(narrowTests(list, { repo: '', sort: 'slowest' }, fleet)).toMatchObject({
      tests: [timed],
      total: 1,
    })
  })

  it('stays that of the file for every other one', () => {
    const every = narrowTests(shopTests, { repo: SHOP, sort: 'all' }, shopFleet)
    expect(every.tests).toEqual(shopTests.tests)
  })
})

describe('the failing tests of the sample data', () => {
  const failing = readTests(failingFile)

  it('are only tests that failed, with how many still do', () => {
    expect(failing.tests.every((t) => t.failed > 0)).toBe(true)
    expect(failing.total).toBe(failing.tests.length)
    expect(failing.failing).toEqual({
      still: failing.tests.filter((t) => !isAside(t) && t.last_outcome === 'failed').length,
      quarantined: failing.tests.filter(isAside).length,
    })
  })

  it('are counted again when a filter leaves some of them out', () => {
    const [first] = failing.tests
    const one = narrowTests(failing, { repo: '', q: first?.title_path.at(-1) ?? '-' }, fleet)
    expect(one.total).toBeLessThan(failing.total)
    expect(one.failing).toEqual({
      still: one.tests.filter((t) => !isAside(t) && t.last_outcome === 'failed').length,
      quarantined: one.tests.filter(isAside).length,
    })
  })
})
