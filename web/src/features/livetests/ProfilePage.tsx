import { Fragment, useState, type ReactNode } from 'react'
import { go } from '../../app/navigate'
import { href } from '../../app/route'
import { duration } from '../../lib/format'
import { nameOf } from '../../lib/repo'
import {
  Badge,
  Cell,
  Empty,
  ErrorState,
  Meter,
  Page,
  Segmented,
  Skeleton,
  Sparkline,
  Table,
  Th,
} from '../../ui'
import { RepoChip, useFollowedRepos } from '../e2e/ChipPicker'
import { ClipText } from '../fleet/ClipText'
import { StackCommands } from '../onboarding/StackCommands'
import { GuidedEmpty, NoFollowedRepos, docsAction } from '../onboarding/empty'
import { useTestHistoryQuery, useTestProfile } from './api'
import { regressionLabel, rowKey, shortPkg, sparkOf } from './derive'
import type { ProfileRow, TestProfile } from './types'
import './live.css'

const ALL = ''
type Window = '10' | '30' | '100'

const secs = (s: number): string => (s >= 10 ? duration(s) : `${s.toFixed(s < 1 ? 2 : 1)}s`)

const History = ({ row }: { row: ProfileRow }) => {
  const { data, isLoading } = useTestHistoryQuery({ repo: row.repo, pkg: row.pkg, name: row.name })
  if (isLoading || !data) return <Skeleton lines={2} />
  if (data.length === 0) return <Empty size="inline" title="No history stored for this test." />
  return (
    <div className="pf-history">
      <Sparkline points={sparkOf(data)} label={`Duration of ${row.name} over ${data.length} runs`} />
      <p className="muted">
        {data.length} runs, oldest to newest: {secs(data[0]?.duration_s ?? 0)} to{' '}
        {secs(data[data.length - 1]?.duration_s ?? 0)}
      </p>
    </div>
  )
}

type Metric = { head: string; tip: string; isAside?: true; value: (r: ProfileRow) => ReactNode }

const besides = (width: string, isAside: boolean): string => (isAside ? `${width} lt-aside` : width)

const Ranking = ({
  id,
  title,
  info,
  rows,
  metric,
  none,
  fleet,
}: {
  id: string
  title: string
  info: ReactNode
  rows: ProfileRow[]
  metric: Metric
  none: string
  fleet: boolean
}) => {
  const [open, setOpen] = useState<string | null>(null)
  const time = besides('lt-w-time', !metric.isAside)
  const measure = besides('lt-w-measure', metric.isAside === true)
  return (
    <Cell id={id} size="grow" title={title} info={info} data={rows}>
      {rows.length === 0 ? (
        <Empty title={none} />
      ) : (
        <Table className="tests-table lt-table" label={title} sticky>
          <thead>
            <tr>
              <Th>Test</Th>
              <Th num className={time} tip="Median and 95th percentile over the analysed runs.">
                p50 / p95
              </Th>
              <Th num className={measure} tip={metric.tip}>
                {metric.head}
              </Th>
            </tr>
          </thead>
          <tbody>
            {rows.map((r) => {
              const k = rowKey(r)
              const expanded = open === k
              return (
                <Fragment key={k}>
                  <tr>
                    <td>
                      <button
                        type="button"
                        className="lt-open"
                        aria-expanded={expanded}
                        onClick={() => setOpen(expanded ? null : k)}
                      >
                        <ClipText className="tests-name" tabbable={false} tip={`${r.pkg} ${r.name}`}>
                          {r.name}
                        </ClipText>
                        <ClipText className="tests-suite mono muted" tabbable={false}>
                          {fleet ? `${nameOf(r.repo)} · ${shortPkg(r.pkg)}` : shortPkg(r.pkg)}
                        </ClipText>
                      </button>
                    </td>
                    <td className={`mono col-num ${time}`}>
                      {secs(r.p50_s)} / {secs(r.p95_s)}
                    </td>
                    <td className={`mono col-num ${measure}`}>{metric.value(r)}</td>
                  </tr>
                  {expanded ? (
                    <tr>
                      <td colSpan={3}>
                        <History row={r} />
                      </td>
                    </tr>
                  ) : null}
                </Fragment>
              )
            })}
          </tbody>
        </Table>
      )}
    </Cell>
  )
}

const Packages = ({ p }: { p: TestProfile }) => (
  <Cell
    id="profile-packages"
    size="grow"
    title="Time by package"
    info="Share of the measured test time each package took."
    data={p.packages}
  >
    {p.packages.length === 0 ? (
      <Empty title="No package timings yet" />
    ) : (
      <ul className="lt-list">
        {p.packages.map((x) => (
          <li key={`${x.repo}${x.pkg}`} className="lt-pkg-bar">
            <ClipText className="mono" tip={`${x.repo} ${x.pkg}`}>
              {shortPkg(x.pkg)}
            </ClipText>
            <span className="mono">
              {Math.round(x.share * 100)}% · {secs(x.total_s)}
            </span>
            <Meter
              value={x.share * 100}
              label={`${x.pkg} took ${Math.round(x.share * 100)}% of the test time`}
            />
          </li>
        ))}
      </ul>
    )}
  </Cell>
)

/** The slowest, most variable, slower and failing tests, and the time of each package. */
export const Grid = ({ p, fleet }: { p: TestProfile; fleet: boolean }) => (
  <div className="profile-grid fill-grid">
    <Ranking
      id="profile-slowest"
      title="Slowest tests"
      info="Ranked by the 95th percentile of each test over the analysed runs."
      rows={p.slowest}
      fleet={fleet}
      none="No test timings yet"
      metric={{ head: 'Runs', tip: 'Runs the test appeared in.', isAside: true, value: (r) => r.runs }}
    />
    <Ranking
      id="profile-variable"
      title="Most variable"
      info="Coefficient of variation: standard deviation over the mean, for tests seen in at least three runs."
      rows={p.variable}
      fleet={fleet}
      none="No variable tests"
      metric={{ head: 'CV', tip: 'Standard deviation over the mean.', value: (r) => r.cv.toFixed(2) }}
    />
    <Ranking
      id="profile-regressions"
      title="Regressions"
      info="Latest run against the median of the earlier runs of the same test; shown at +50% and at least 50 ms slower."
      rows={p.regressions}
      fleet={fleet}
      none="No test got slower"
      metric={{
        head: 'Latest',
        tip: 'Latest duration and the change against the median.',
        value: (r) => (
          <>
            {secs(r.latest_s)} <Badge tone="warn">{regressionLabel(r.regression_pct)}</Badge>
          </>
        ),
      }}
    />
    <Ranking
      id="profile-failing"
      title="Most failing"
      info="Tests that failed in the analysed runs, by failure count."
      rows={p.failing}
      fleet={fleet}
      none="No test failed"
      metric={{ head: 'Failed', tip: 'Failed runs over runs seen.', value: (r) => `${r.failed}/${r.runs}` }}
    />
    <Packages p={p} />
  </div>
)

function Body({ repo, window }: { repo: string; window: Window }) {
  const { data, isLoading, isError, error, refetch } = useTestProfile(repo, Number(window))
  if (isError && data === undefined) return <ErrorState error={error} onRetry={() => void refetch()} />
  if (isLoading || data === undefined)
    return (
      <Cell
        id="profile-loading"
        size="s"
        title="Loading the times of the tests"
        meta={`Up to ${window} runs`}
      >
        <Skeleton lines={4} />
      </Cell>
    )
  if (data.tests === 0)
    return (
      <Cell
        id="profile-setup"
        size="m"
        title="Record per-test timings"
        meta={`Up to ${window} runs · ${repo || 'All repositories'}`}
      >
        <div className="pf-setup">
          <GuidedEmpty
            title="No per-test results stored yet"
            why="Capture test output and connect the file to the sampler. Timings appear after a run finishes."
            action={docsAction('guide/04-sampler-action.md', 'Connect the test output', '#test-progress')}
          />
          <StackCommands mode="sampler" />
        </div>
      </Cell>
    )
  return <Grid p={data} fleet={repo === ALL} />
}

/** Shows stored test timings or setup for the selected repository and sample window. */
export function ProfilePage({ repo = ALL }: { repo?: string }) {
  const { repos, none } = useFollowedRepos()
  const [window, setWindow] = useState<Window>('30')
  if (none)
    return (
      <Page title="Test speed" width="wide">
        <NoFollowedRepos />
      </Page>
    )
  return (
    <Page
      title="Test speed"
      subtitle="Which tests take longest, vary most, got slower or fail, from the results the sampler stored."
      width="wide"
      actions={
        <>
          <Segmented<Window>
            label="Runs analysed"
            value={window}
            onChange={setWindow}
            options={[
              { value: '10', label: '10 runs' },
              { value: '30', label: '30 runs' },
              { value: '100', label: '100 runs' },
            ]}
          />
          <RepoChip
            repos={repos}
            value={repo}
            onSelect={(v) => {
              go(href({ name: 'profile', ...(v ? { repo: v } : {}) }))
            }}
          />
        </>
      }
    >
      <div className="page-body">
        <Body repo={repo} window={window} />
      </div>
    </Page>
  )
}
