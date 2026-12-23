import { useMemo, useState } from 'react'
import { href, useScopeRepo } from '../../../app/route'
import { duration, pct } from '../../../lib/format'
import { skippedText } from '../../../model/skipped'
import { Badge, Cell, ErrorState, Skeleton, Table, Td, Th, useFirstLoad } from '../../../ui'
import { ClipText } from '../../fleet/ClipText'
import { docsAction, GuidedEmpty } from '../../onboarding/empty'
import { useTests } from './api'
import { firstSort, sortAfter, sortTests, testKey, testsOf, type TestColumn } from './rank'
import type { TestsCoverage, TestStat, VtcSummary } from './types'
import './tests.css'

const NoReports = ({ coverage: { globs, skipped } }: { coverage: TestsCoverage }) =>
  skipped.length > 0 ? (
    <GuidedEmpty
      title="No test report could be used"
      why={`The runs have test reports, but each one was left out: ${skippedText(skipped)}.`}
      action={docsAction('CONFIG.md', 'Configure the test reports', '#tests')}
    />
  ) : (
    <GuidedEmpty
      title="No JUnit reports found"
      why={
        <>
          Upload the test report with <span className="mono">actions/upload-artifact</span> under a name that
          matches <span className="mono">{globs.join(', ') || '*junit*'}</span>, for example{' '}
          <span className="mono">name: junit-results</span>.
        </>
      }
      action={docsAction('CONFIG.md', 'Configure the artifact names', '#tests')}
    />
  )

const coverageNote = (c: TestsCoverage): string =>
  `${c.runs_with_reports} of ${c.runs_scanned} runs had a report` +
  (c.runs_failed > 0 ? `, ${c.runs_failed} could not be read` : '') +
  (c.skipped.length > 0 ? `, reports left out: ${skippedText(c.skipped)}` : '') +
  (c.truncated ? ', newest runs only' : '')

const vtcNote = (v: VtcSummary): string =>
  v.records === 0 || v.cache_units === 0
    ? ''
    : `, vtc cache ${pct(v.hit_rate * 100)} hit, ${duration(v.saved_ms / 1000)} saved`

type Column = { by: TestColumn; label: string; tip?: string }

const columns: readonly Column[] = [
  { by: 'p50', label: 'Usual', tip: 'Half of its runs took this long or less.' },
  { by: 'p95', label: 'Slowest 5%', tip: '5 of 100 runs took this long or longer.' },
  { by: 'runs', label: 'Runs' },
  { by: 'failed', label: 'Failed', tip: 'Runs in which it failed or stopped with an error.' },
  {
    by: 'flaky',
    label: 'Flaky',
    tip: 'Runs in which it failed and then passed on a retry, or failed while another run of the same commit passed it.',
  },
]

const retries: Column = { by: 'retries', label: 'Retries', tip: 'Reruns vtc made of it inside its runs.' }

const Count = ({ value }: { value: number }) => (value > 0 ? value : <span className="muted">0</span>)

const figureOf = (t: TestStat, by: TestColumn) => {
  switch (by) {
    case 'p50':
      return duration(t.p50_s)
    case 'p95':
      return duration(t.p95_s)
    case 'runs':
      return t.runs
    case 'failed':
      return <Count value={t.failed} />
    case 'flaky':
      return <Count value={t.flaky} />
    default:
      return <Count value={t.retries} />
  }
}

/** The tests of a repository in one table: a click on a column says which are slow, which fail and which are flaky. */
export const TestsTable = ({ tests }: { tests: readonly TestStat[] }) => {
  const [sort, setSort] = useState(firstSort)
  const rows = useMemo(() => sortTests(tests, sort), [tests, sort])
  const shown = tests.some((t) => t.retries > 0) ? [...columns, retries] : columns
  const headOf = (by: TestColumn) => ({
    sorted: sort.by === by ? sort.dir : null,
    onSort: () => setSort((was) => sortAfter(was, by)),
  })
  return (
    <Table
      label="Tests"
      className={shown.length > columns.length ? 'tests-table has-retries' : 'tests-table'}
      sticky
      stack
    >
      <thead>
        <tr>
          <Th {...headOf('name')}>Test</Th>
          <Th>Suite</Th>
          {shown.map((c) => (
            <Th key={c.by} num {...(c.tip ? { tip: c.tip } : {})} {...headOf(c.by)}>
              {c.label}
            </Th>
          ))}
        </tr>
      </thead>
      <tbody>
        {rows.map((t) => (
          <tr key={testKey(t)}>
            <Td className="col-main">
              <span className="dt-cell">
                <ClipText {...(t.file ? { tip: `${t.name} (${t.file})` } : {})}>{t.name}</ClipText>
                {t.project ? <Badge tone="neutral">{t.project}</Badge> : null}
                {t.vtc ? (
                  <Badge tone="neutral" title="Read from a vtc run record">
                    vtc
                  </Badge>
                ) : null}
              </span>
            </Td>
            <Td className="col-main muted">
              <ClipText>{t.suite}</ClipText>
            </Td>
            {shown.map((c) => (
              <Td key={c.by} label={c.label} className="col-num mono">
                {figureOf(t, c.by)}
              </Td>
            ))}
          </tr>
        ))}
      </tbody>
    </Table>
  )
}

/** The slowest, the most failing and the flakiest tests of the open repository, read from the reports its runs uploaded. */
export const TestsPanel = () => {
  const repo = useScopeRepo() ?? ''
  const { data, isLoading, isError, error, refetch } = useTests()
  const loading = useFirstLoad(isLoading, data !== undefined)
  const tests = useMemo(() => (data ? testsOf(data) : []), [data])
  return (
    <Cell
      id="insights-tests"
      size="fill"
      title="Tests"
      info="The slowest tests, the ones that fail most and the flakiest ones, from the test reports of the runs. Skipped cases are left out."
      meta={data && tests.length > 0 ? coverageNote(data.coverage) + vtcNote(data.vtc) : undefined}
      data={tests}
      seeAll={{ to: href({ name: 'e2e', only: repo, tab: 'tests' }), label: 'All test results' }}
    >
      {isError && data === undefined ? (
        <ErrorState error={error} onRetry={refetch} />
      ) : loading || data === undefined ? (
        <Skeleton lines={8} />
      ) : data.coverage.runs_with_reports === 0 ? (
        <NoReports coverage={data.coverage} />
      ) : tests.length === 0 ? (
        <GuidedEmpty title="No test was timed" why="The reports of these runs name no test that ran." />
      ) : (
        <TestsTable tests={tests} />
      )}
    </Cell>
  )
}
