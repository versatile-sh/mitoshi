import { timeQuery, useTimeRange } from '../../app/range'
import { runHref } from '../../app/route'
import { count, plural, relative, shortSha } from '../../lib/format'
import { RELATIVE_TICK_MS, useNow } from '../../lib/now'
import { nameOf } from '../../lib/repo'
import {
  Badge,
  Cell,
  Empty,
  ErrorState,
  RelativeTime,
  Skeleton,
  Stat,
  StatGrid,
  Table,
  Td,
  Th,
} from '../../ui'
import { outcomeLabel } from '../e2e/derive'
import '../e2e/e2e.css'
import { OpenHead } from '../e2e/OpenHead'
import { LongName, Marked, OutcomeIcon, RowName } from '../e2e/parts'
import { PastPanels } from '../e2e/PastPanels'
import { PastStrip, runName, STRIP_RESULTS, type StripResult } from '../e2e/PastStrip'
import { useFlakyHistoryQuery } from './api'
import {
  commitsOf,
  impactOf,
  observationsOf,
  runsOf,
  type FlakyCommit,
  type FlakyRun,
  type Impact,
} from './derive'
import { quarantineText } from './quarantine'
import { QuarantineButton } from './Quarantining'
import type { FlakyTest } from './types'

const resultOf = (run: FlakyRun): StripResult => ({
  run_id: run.id,
  run_attempt: run.attempt,
  run_number: run.number,
  workflow: run.workflow,
  branch: run.branch,
  sha: run.sha,
  at: run.at,
  outcome: run.outcome,
  duration_ms: null,
})

const nameOfRun = (run: FlakyRun): string => runName(resultOf(run))

const aboutRun = (run: FlakyRun, test: FlakyTest): string =>
  [run.branch, run.attempt > 1 ? `attempt ${run.attempt}` : '', test.project ? '' : run.project]
    .filter(Boolean)
    .join(' · ')

type CommitsProps = { test: FlakyTest; commits: readonly FlakyCommit[]; now: number }

/** The runs of a test, those of one commit together, each with its result and a link to its tests. A commit that both failed and passed says so on each of its runs. */
export const Commits = ({ test, commits, now }: CommitsProps) => (
  <Table className="ln-table e2e-table e2e-past-list" label="Every run of this test" sticky>
    <thead>
      <tr>
        <Th>Run</Th>
        <Th className="e2e-w-commit e2e-opt-project">Commit</Th>
        <Th num className="e2e-w-num">
          When
        </Th>
      </tr>
    </thead>
    <tbody>
      {commits.flatMap((c) =>
        c.runs.map((run) => (
          <tr key={`${run.id}-${run.project}`}>
            <Td label="Run">
              <span className="dt-cell">
                <OutcomeIcon outcome={run.outcome} />
                <Marked
                  marks={
                    c.flip ? (
                      <Badge tone="warn">{c.both ? 'Failed and passed' : 'Passed on a retry'}</Badge>
                    ) : null
                  }
                >
                  <RowName
                    to={runHref({ repo: test.repo, id: run.id, attempt: run.attempt }, { tab: 'tests' })}
                    tip={[
                      nameOfRun(run),
                      outcomeLabel[run.outcome].toLowerCase(),
                      aboutRun(run, test),
                      shortSha(c.sha),
                    ]
                      .filter(Boolean)
                      .join(', ')}
                    trail={aboutRun(run, test)}
                    sub={[aboutRun(run, test), shortSha(c.sha)].filter(Boolean).join(' · ')}
                  >
                    {nameOfRun(run)}
                  </RowName>
                </Marked>
              </span>
            </Td>
            <Td label="Commit" className="mono ln-quiet e2e-opt-project">
              {shortSha(c.sha) || '–'}
            </Td>
            <Td label="When" className="col-num mono">
              {run.at ? <RelativeTime at={run.at} now={now} /> : '–'}
            </Td>
          </tr>
        )),
      )}
    </tbody>
  </Table>
)

const Figures = ({ test: t, impact }: { test: FlakyTest; impact: Impact | null }) => {
  const now = useNow(RELATIVE_TICK_MS)
  return (
    <div className="e2e-tiles">
      <StatGrid compact>
        <Stat
          id="flaky-flips"
          title="Failed and passed"
          info="Commits that both failed and passed the test, in separate runs or on a retry. The code was the same, so the test is what changed its mind."
          {...(t.shas > 0 ? { value: count(t.flips), sub: `of ${plural(t.shas, 'commit')}` } : {})}
          tone={t.flips > 0 ? 'warn' : 'neutral'}
        />
        <Stat
          id="flaky-failed"
          title="Still failed at the end"
          info="Runs that ended with the test failed, so somebody had to look or to run it again."
          {...(impact ? { value: count(impact.failed), sub: `of ${plural(impact.total, 'run')}` } : {})}
          tone={impact && impact.failed > 0 ? 'danger' : 'neutral'}
        />
        <Stat
          id="flaky-last"
          title="Last time"
          info="When a commit last both failed and passed the test."
          {...(t.last_flip ? { value: relative(t.last_flip, now) } : {})}
          sub={t.last_seen ? `last run ${relative(t.last_seen, now)}` : undefined}
        />
      </StatGrid>
    </div>
  )
}

type HistoryProps = { test: FlakyTest; fleet: boolean; onClose?: (() => void) | undefined }

/** A flaky test beside the list it was opened in: how often it changed its mind, a column for each run, and every run by the commit it ran on. */
export const History = ({ test, fleet, onClose }: HistoryProps) => {
  const time = useTimeRange()
  const now = useNow(RELATIVE_TICK_MS)
  const { currentData, isError, error, refetch } = useFlakyHistoryQuery({
    repo: test.repo,
    suite: test.suite,
    name: test.name,
    ...timeQuery(time),
  })
  const seen = currentData ? observationsOf(test, currentData.observations) : []
  const runs = runsOf(seen)
  return (
    <div className="e2e-one">
      <OpenHead
        name={
          <h2 className="e2e-title">
            <LongName>{test.name}</LongName>
          </h2>
        }
        place={[fleet ? nameOf(test.repo) : '', test.suite, test.project].filter(Boolean).join(' · ')}
        tools={
          <QuarantineButton
            target={{
              repo: test.repo,
              suite: test.suite,
              name: test.name,
              ...(test.file ? { file: test.file } : {}),
            }}
            held={test.quarantine}
          />
        }
        closeLabel="Close the test"
        onClose={onClose}
      >
        {test.quarantine ? <p className="e2e-past">{quarantineText(test.quarantine)}</p> : null}
      </OpenHead>
      <div className="e2e-one-body">
        <Figures test={test} impact={currentData ? impactOf(runs) : null} />
        {currentData && runs.length === 0 ? (
          <Empty title="No run of this test in this time range" />
        ) : (
          <PastPanels
            over={onClose !== undefined}
            past={
              <Cell
                id="flaky-over-time"
                size="flow"
                reason="A drawing of one height."
                title="Results over time"
                meta={runs.length > STRIP_RESULTS ? `the newest ${STRIP_RESULTS} runs` : undefined}
                info="One column for each run, the newest at the end, in the colour of its result. A column opens its run."
              >
                {currentData ? (
                  <PastStrip
                    results={runs.map(resultOf)}
                    median={null}
                    to={(r) =>
                      runHref({ repo: test.repo, id: r.run_id, attempt: r.run_attempt }, { tab: 'tests' })
                    }
                  />
                ) : isError ? (
                  <ErrorState error={error} onRetry={() => void refetch()} />
                ) : (
                  <Skeleton lines={2} />
                )}
              </Cell>
            }
            list={(size) => (
              <Cell
                id="flaky-commits"
                {...size}
                body="list"
                title="Results"
                meta={currentData ? plural(runs.length, 'run') : undefined}
              >
                {currentData ? (
                  <Commits test={test} commits={commitsOf(seen)} now={now} />
                ) : (
                  <Skeleton lines={8} />
                )}
              </Cell>
            )}
          />
        )}
      </div>
    </div>
  )
}
