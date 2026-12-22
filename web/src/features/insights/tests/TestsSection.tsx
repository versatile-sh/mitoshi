import type { ReactNode } from 'react'
import { duration } from '../../../lib/format'
import { pct } from '../../../lib/format'
import { skippedText } from '../../../model/skipped'
import { Badge, Cell, Empty, ErrorState, Skeleton, Table, Th } from '../../../ui'
import { ClipText } from '../../fleet/ClipText'
import { GuidedEmpty, docsAction } from '../../onboarding/empty'
import { useTests } from './api'
import type { TestStat, TestsCoverage, VtcSummary } from './types'
import './tests.css'

const rate = (t: TestStat): string => `${t.failed}/${t.runs}`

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
    : ` · vtc cache ${pct(v.hit_rate * 100)} hit, ${duration(v.saved_ms / 1000)} saved`

const Ranking = ({
  id,
  title,
  info,
  rows,
  column,
  value,
  none,
  meta,
  retries = false,
}: {
  id: string
  title: string
  info: ReactNode
  rows: TestStat[]
  column: string
  value: (t: TestStat) => string
  none: string
  meta: string
  retries?: boolean
}) => (
  <Cell id={id} scroll title={title} info={info} meta={meta} data={rows}>
    {rows.length === 0 ? (
      <Empty title={none} />
    ) : (
      <Table className="tests-table" label={title} sticky>
        <thead>
          <tr>
            <Th>Test</Th>
            <Th
              num
              className="tests-w-time"
              tip="Median and 95th percentile of the duration over the scanned runs."
            >
              p50 / p95
            </Th>
            <Th num className="tests-w-count">
              {column}
            </Th>
            {retries && (
              <Th num className="tests-w-count" tip="Reruns vtc made of the test inside its runs.">
                Retries
              </Th>
            )}
          </tr>
        </thead>
        <tbody>
          {rows.map((t) => (
            <tr key={`${t.repo}#${t.workflow}#${t.suite}#${t.name}#${t.project ?? ''}#${t.file ?? ''}`}>
              <td>
                <ClipText
                  className="tests-name"
                  tip={`${[t.suite, t.name, t.project].filter(Boolean).join(' · ')}${t.file ? ` (${t.file})` : ''}`}
                >
                  {t.name}
                </ClipText>
                <span className="tests-sub">
                  <ClipText className="tests-suite mono muted">{t.suite}</ClipText>
                  {t.project ? <Badge tone="neutral">{t.project}</Badge> : null}
                  {t.vtc && (
                    <Badge tone="info" title="Read from a vtc run record">
                      vtc
                    </Badge>
                  )}
                </span>
              </td>
              <td className="mono col-num">
                {duration(t.p50_s)} / {duration(t.p95_s)}
              </td>
              <td className="mono col-num">{value(t)}</td>
              {retries && <td className="mono col-num">{t.retries > 0 ? t.retries : '–'}</td>}
            </tr>
          ))}
        </tbody>
      </Table>
    )}
  </Cell>
)

/** Slowest, failing and flaky tests of the open repository, read from the JUnit artifacts of its runs. */
export const TestsSection = () => {
  const { data, isLoading, isError, error, refetch } = useTests()
  if (isError && data === undefined)
    return (
      <Cell id="insights-tests-error" body="list" title="Tests">
        <ErrorState error={error} onRetry={refetch} />
      </Cell>
    )
  if (isLoading || data === undefined)
    return (
      <Cell id="insights-tests-loading" body="list" title="Tests" data={[]}>
        <Skeleton lines={4} />
      </Cell>
    )
  if (data.coverage.runs_with_reports === 0)
    return (
      <Cell id="insights-tests" title="Tests" meta={coverageNote(data.coverage)} data={[]}>
        <NoReports coverage={data.coverage} />
      </Cell>
    )
  const meta = coverageNote(data.coverage) + vtcNote(data.vtc)
  return (
    <div className="tests-grid">
      <Ranking
        id="insights-tests-slowest"
        title="Slowest tests"
        info="Tests ordered by the 95th percentile of their duration across the scanned runs. Skipped cases are left out."
        rows={data.slowest}
        column="Runs"
        value={(t) => String(t.runs)}
        none="No timed tests in the reports."
        meta={meta}
      />
      <Ranking
        id="insights-tests-failing"
        title="Most failing tests"
        info="Tests that failed or errored, ordered by how many scanned runs they failed in."
        rows={data.failing}
        column="Failed"
        value={rate}
        none="No test failed in the scanned runs."
        meta={meta}
      />
      <Ranking
        id="insights-tests-flaky"
        title="Flakiest tests"
        info="Tests that failed and then passed on a retry inside one run, or failed in one run and passed in another run of the same commit."
        rows={data.flaky}
        column="Flaky"
        value={(t) => `${t.flaky}×`}
        none="No flaky test found."
        meta={meta}
        retries={data.flaky.some((t) => t.retries > 0)}
      />
    </div>
  )
}
