import type { ReactElement } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it, vi } from 'vite-plus/test'
import { count } from '../../lib/format'
import { ViewList } from '../interface/InterfaceLists'
import { PackageRows } from '../livetests/SpeedRows'
import { compareBase, comparedTest, delta, runComparison, toolComparison } from './compareData'
import { CompareView } from './CompareView'
import { ErrorRows, ErrorTestRows } from './ErrorRows'
import { SpecStatRows, SuiteRows, TestStatRows } from './StatRows'
import { Totals } from './RunTotals'
import { e2eRun, testStat, totals } from './testData'

vi.stubGlobal('location', { pathname: '/', search: '' })

const MANY = 12_345
const many = totals({ tests: 54_321, passed: 41_975, failed: MANY, flaky: 1, skipped: 1200, not_run: 1300 })
const run = e2eRun({ totals: many })

const seen = {
  runs: MANY,
  first_at: '2026-12-10T10:00:00Z',
  last_at: '2026-12-20T10:00:00Z',
  last_run: { run_id: 90, run_attempt: 2, run_number: 12, workflow: 'e2e', branch: 'main', sha: 'abcdef1' },
}
const stat = testStat({ runs: 54_321, failed: MANY, flaky: MANY, severity: 'often', failure_rate: 0.2 })
const answered = {
  currentData: runComparison([
    toolComparison({
      totals: many,
      base: compareBase({ totals: many }),
      removed: delta([comparedTest()], { count: MANY }),
    }),
  ]),
  isError: false,
  error: undefined,
  reading: false,
  refetch: vi.fn(),
}

const lists: Record<string, ReactElement> = {
  'the figures of a run': <Totals run={run} tools={[run]} focus={{}} link={() => '/'} />,
  'the suites': (
    <SuiteRows
      suites={[{ ...stat, tests: MANY, last_run_id: 128, last_run_attempt: 1 }]}
      fleet
      to={() => '/'}
    />
  ),
  'the failing tests': <TestStatRows tests={[stat]} tab="tests" fleet to={() => '/'} />,
  'the flaky tests': <TestStatRows tests={[stat]} tab="flaky" fleet to={() => '/'} />,
  'the files': <SpecStatRows specs={[{ ...stat, path: 'a.spec.ts', projects: [], tests: MANY }]} fleet />,
  'the errors': (
    <ErrorRows
      errors={[
        {
          ...seen,
          repo: 'o/r',
          id: 'a',
          frameworks: ['playwright'],
          message: 'Error',
          count: MANY,
          tests: MANY,
          duration_ms: null,
        },
      ]}
      fleet
    />
  ),
  'the tests of an error': (
    <ErrorTestRows
      repo="o/r"
      tests={[{ ...seen, id: 'a', spec: 'a.spec.ts', project: '', title_path: ['a'], framework: 'cypress' }]}
    />
  ),
  'the comparison with the base': (
    <CompareView report={run} answer={answered} focus={{}} to={() => '/'} none={null} />
  ),
  'the views of the interface': (
    <ViewList
      views={[
        {
          view: '/a',
          tests: MANY,
          state: null,
          fresh: null,
          untested: MANY,
          problems: MANY,
          used: MANY,
          controls: 54_321,
        },
      ]}
      shared={{ controls: 54_321, used: MANY }}
      unopened={[]}
      open={undefined}
      to={() => '/'}
      toShared="/"
    />
  ),
  'the packages': (
    <PackageRows
      packages={[{ repo: 'o/r', pkg: 'a', total_s: 1, share: 1, tests: MANY }]}
      label="Packages"
      fleet
      note={{ count: count(MANY) }}
    />
  ),
}

const textOf = (out: string): string => out.replaceAll(/<[^>]*>/g, ' ')

describe('a count of thousands', () => {
  it.each(Object.keys(lists))('has its thousands apart, as every other one, in %s', (name) => {
    const text = textOf(renderToStaticMarkup(lists[name]))
    expect(text).toContain(count(MANY))
    expect(text).not.toMatch(/\d{4}/)
  })
})
