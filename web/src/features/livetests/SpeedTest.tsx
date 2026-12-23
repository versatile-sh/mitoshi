import { runHref } from '../../app/route'
import { count, plural } from '../../lib/format'
import { nameOf } from '../../lib/repo'
import { Cell, Empty, ErrorState, Skeleton, Stat, StatGrid } from '../../ui'
import { ms, slowestText } from '../e2e/derive'
import '../e2e/e2e.css'
import { OpenHead } from '../e2e/OpenHead'
import { LongName } from '../e2e/parts'
import { PastPanels } from '../e2e/PastPanels'
import { PastStrip, STRIP_RESULTS, type StripResult } from '../e2e/PastStrip'
import { PastResults } from '../e2e/TestHistory'
import type { PastResult } from '../e2e/types'
import { useTestHistoryQuery } from './api'
import { changeText } from './derive'
import type { HistoryPoint, ProfileRow } from './types'

const SLOWER = 0.5

const outcomes = { pass: 'passed', fail: 'failed', skip: 'skipped' } as const

/** The runs of a test as the strip and the list of results have them, the newest first; what a run sends while it runs has no retries. */
export const resultsOf = (points: readonly HistoryPoint[]): PastResult[] =>
  points
    .map((p) => ({
      run_id: p.run_id,
      run_attempt: p.attempt,
      run_number: p.run_number,
      workflow: p.workflow,
      branch: p.branch,
      sha: p.sha,
      at: p.at,
      outcome: outcomes[p.outcome],
      duration_ms: p.duration_s * 1000,
      retries: null,
    }))
    .toReversed()

const Figures = ({ row }: { row: ProfileRow }) => (
  <div className="e2e-tiles">
    <StatGrid compact>
      <Stat
        id="speed-usual"
        title="Usual duration"
        info="Half of these runs took this long or less."
        value={ms(row.p50_s * 1000)}
        sub={slowestText(row.p95_s * 1000)}
      />
      <Stat
        id="speed-newest"
        title="Newest run"
        info="Its time in the newest run, against the usual time of the runs before."
        value={ms(row.latest_s * 1000)}
        tone={row.regression_pct >= SLOWER ? 'warn' : 'neutral'}
        sub={
          row.runs > 1 ? `${changeText(row.regression_pct)} against the runs before` : 'the only run so far'
        }
      />
      <Stat
        id="speed-spread"
        title="Spread"
        info="How far its times usually lie from their average, as a share of it. With a small one the time of the next run can be told."
        value={`${Math.round(row.cv * 100)}%`}
        sub={`around an average of ${ms(row.mean_s * 1000)}`}
      />
      <Stat
        id="speed-failed"
        title="Failed"
        info="The runs where the test failed."
        value={count(row.failed)}
        tone={row.failed > 0 ? 'danger' : 'neutral'}
        sub={`of ${plural(row.runs, 'run')}`}
      />
    </StatGrid>
  </div>
)

type SpeedTestProps = { row: ProfileRow; runs: number; fleet: boolean; onClose?: (() => void) | undefined }

/** One test beside the list it was opened in: its figures over these runs, a column for each run and the list of them. */
export const SpeedTest = ({ row, runs, fleet, onClose }: SpeedTestProps) => {
  const { currentData, isError, error, refetch } = useTestHistoryQuery({
    repo: row.repo,
    pkg: row.pkg,
    name: row.name,
    runs,
  })
  const results = resultsOf(currentData ?? [])
  const to = (r: StripResult): string =>
    runHref({ repo: row.repo, id: r.run_id, attempt: r.run_attempt }, { tab: 'tests' })
  return (
    <div className="e2e-one">
      <OpenHead
        name={
          <h2 className="e2e-title">
            <LongName>{row.name}</LongName>
          </h2>
        }
        place={[fleet ? nameOf(row.repo) : '', row.pkg].filter(Boolean).join(' · ')}
        closeLabel="Close the test"
        onClose={onClose}
      />
      <div className="e2e-one-body">
        <Figures row={row} />
        {currentData && results.length === 0 ? (
          <Empty title="No run of this test is stored any more" />
        ) : (
          <PastPanels
            over={onClose !== undefined}
            past={
              <Cell
                id="speed-over-time"
                size="flow"
                reason="A drawing of one height."
                title="Time by run"
                meta={results.length > STRIP_RESULTS ? `the newest ${STRIP_RESULTS} runs` : undefined}
                info="One column for each run, the newest at the end. Its height is the duration and its colour the result. The line across is the usual time."
              >
                {currentData ? (
                  <PastStrip results={results} to={to} median={row.p50_s * 1000} />
                ) : isError ? (
                  <ErrorState error={error} onRetry={() => void refetch()} />
                ) : (
                  <Skeleton lines={4} />
                )}
              </Cell>
            }
            list={(size) => (
              <Cell
                id="speed-runs"
                {...size}
                body="list"
                title="Runs"
                meta={currentData ? plural(results.length, 'run') : undefined}
              >
                {currentData ? <PastResults results={results} to={to} /> : <Skeleton lines={6} />}
              </Cell>
            )}
          />
        )}
      </div>
    </div>
  )
}
