import { describe, expect, it } from 'vite-plus/test'
import fleetFile from '../../../public/demo/e2e.json'
import errorsFile from '../../../public/demo/e2e/errors.json'
import specsFile from '../../../public/demo/e2e/specs.json'
import suitesFile from '../../../public/demo/e2e/suites.json'
import flakyFile from '../../../public/demo/e2e/tests-flaky.json'
import { narrowErrors, narrowFleet, narrowSpecs, narrowSuites, narrowTests } from './demoFilter'
import { readErrors } from './errorStats'
import { readFleet, readSpecs, readSuites, readTests } from './read'

const REPO = 'versatile-sh/vtc'
const fleet = readFleet(fleetFile)
const flaky = readTests(flakyFile)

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
