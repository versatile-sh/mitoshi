import { useMemo, type ReactNode } from 'react'
import { duration, pct, plural, relative } from '../../lib/format'
import { useRoomForLists } from '../../lib/media'
import { RELATIVE_TICK_MS, useNow } from '../../lib/now'
import { usePrefs } from '../../lib/prefs'
import { ratesOver } from '../../lib/rates'
import { nameOf } from '../../lib/repo'
import type { RunSummary } from '../../model/types'
import { Button, Cell, ErrorState, Page, Stat, StatGrid, useFirstLoad } from '../../ui'
import { ClipText } from '../fleet/ClipText'
import { saveCsv } from '../fleet/csv'
import { ROOM_ROWS } from '../fleet/room'
import { usePlaceQuery } from '../fleet/usePlaceQuery'
import { NoFollowedRepos } from '../onboarding/empty'
import { greenReading, redNow, timeToGreen } from '../trends/ci'
import { Most, OverTime } from './FailureCharts'
import { useFleetFailures } from './fleetApi'
import {
  causesCsv,
  causesOf,
  failedRunsCsv,
  filterRows,
  isFailFiltered,
  readFailFilter,
  writeFailFilter,
  type FailedRow,
  type FailFilter,
} from './fleetCauses'
import { WhyPanel } from './WhyPanel'
import '../run/parts.css'
import '../fleet/fleetPage.css'
import '../insights/insights.css'
import '../insights/fleetInsights.css'
import './fleetFailures.css'

type FiguresProps = { runs: RunSummary[]; rows: FailedRow[]; loading: boolean }

/** How many runs failed, what is red now, how long it stays red, and what was flaky. */
export const Figures = ({ runs, rows, loading }: FiguresProps) => {
  const now = useNow(RELATIVE_TICK_MS)
  const rates = useMemo(() => ratesOver(runs), [runs])
  const red = useMemo(() => redNow(runs), [runs])
  const green = useMemo(() => timeToGreen(runs), [runs])
  const read = rows.filter((r) => r.read)
  const flaky = read.filter((r) => r.kind === 'flaky').length
  const first = red[0]
  return (
    <StatGrid>
      <Stat
        id="failures-count"
        title="Failed runs"
        info="Runs that failed or timed out. The share is of the runs that passed or failed: cancelled and skipped runs do not count."
        {...(loading ? {} : { value: String(rows.length) })}
        {...(rows.length > 0 ? { drill: { to: '/failures?view=runs', label: 'List the failed runs' } } : {})}
        sub={
          loading
            ? ''
            : rates.failedPct === null
              ? 'No run passed or failed'
              : `${pct(rates.failedPct, 1)} of ${plural(rates.of, 'run')}`
        }
      />
      <Stat
        id="failures-red"
        title="Red now"
        info="Workflows whose newest finished run on the default branch failed. Scheduled runs count; pull requests do not."
        {...(loading || green.runs === 0 ? {} : { value: String(red.length) })}
        tone={red.length > 0 ? 'danger' : green.runs > 0 ? 'ok' : 'neutral'}
        sub={
          loading ? (
            ''
          ) : first ? (
            <span className="fail-red">
              <ClipText>{`${nameOf(first.repo)} ${first.workflow}`}</ClipText>
              <span>{`broke ${relative(new Date(first.startedAt).toISOString(), now)}`}</span>
            </span>
          ) : green.runs > 0 ? (
            'Every default branch is green'
          ) : (
            greenReading(green)
          )
        }
        {...(first ? { drill: { to: '/failures?red=1', label: 'Show what is red now' } } : {})}
      />
      <Stat
        id="failures-green"
        title="Time to green"
        info="How long the default branches stay red: from the first failed run of a workflow to its next successful one. The middle one of the red times that ended in the range."
        {...(loading ? {} : { value: green.enough ? duration(green.medianS) : '–' })}
        sub={loading ? '' : greenReading(green)}
      />
      <Stat
        id="failures-flaky"
        title="Flaky failures"
        info="Failed runs whose every cause also passed on the same commit: a rerun turns them green, the code is not to blame."
        {...(loading ? {} : { value: read.length > 0 ? String(flaky) : '–' })}
        {...(flaky > 0 ? { drill: { to: '/failures?kind=flaky', label: 'Show only these' } } : {})}
        sub={
          loading
            ? ''
            : read.length > 0
              ? `${pct((100 * flaky) / read.length)} of ${plural(read.length, 'failed run')} read`
              : 'No failed run read yet'
        }
      />
    </StatGrid>
  )
}

const Shell = ({ actions, children }: { actions?: ReactNode; children: ReactNode }) => (
  <Page
    title="Failures"
    subtitle="Why runs fail across the followed repositories, and what is red now."
    width="wide"
    {...(actions ? { actions } : {})}
  >
    {children}
  </Page>
)

/** Why the followed repositories fail: what is red now, the causes that fail most runs, when they happen and which jobs, steps and tests they are. */
export const FleetFailuresPage = () => {
  const { data, repos, runs, rows, reading, why, isLoading, isError, error, refetch } = useFleetFailures()
  const first = useFirstLoad(isLoading, data !== undefined)
  const loading = first || (why.isLoading && rows.length > 0)
  const room = useRoomForLists(ROOM_ROWS)
  const now = useNow(null)
  const { timezone } = usePrefs()
  const [query, change] = usePlaceQuery()
  const filter = useMemo(() => readFailFilter(query), [query])
  const shown = useMemo(() => filterRows(rows, filter, timezone), [rows, filter, timezone])
  const causes = useMemo(() => causesOf(shown), [shown])
  const finished = useMemo(() => runs.filter((r) => r.status === 'completed').length, [runs])
  const onFilter = (next: Partial<FailFilter>): void => change((q) => writeFailFilter(q, next))

  if (repos.length === 0 || (isError && data === undefined))
    return (
      <Shell>
        <div className="page-body fill-grid">
          <Cell id="fleet-failures" size="fill" title="Causes">
            {repos.length === 0 ? (
              <NoFollowedRepos />
            ) : (
              <ErrorState error={error} onRetry={() => void refetch()} />
            )}
          </Cell>
        </div>
      </Shell>
    )
  const asRuns = filter.view === 'runs'
  const alone = !loading && rows.length === 0
  const chart = { runs, rows, filter, loading, room, onFilter }
  return (
    <Shell
      actions={
        <Button
          variant="ghost"
          icon="download"
          disabled={loading || (asRuns ? shown.length : causes.length) === 0}
          aria-label={`Save the ${asRuns ? 'failed runs' : 'causes'} ${isFailFiltered(filter) ? 'shown ' : ''}as CSV`}
          onClick={() =>
            saveCsv(
              `mitoshi-${asRuns ? 'failed-runs' : 'causes'}-${new Date(now).toISOString().slice(0, 10)}.csv`,
              asRuns ? failedRunsCsv(shown) : causesCsv(causes),
            )
          }
        >
          CSV
        </Button>
      }
    >
      <div className="page-body fill-host">
        <Figures runs={runs} rows={rows} loading={loading} />
        <div className={`panel-frame${alone ? '' : ' fleet-frame fail-frame'}${room ? '' : ' is-whole'}`}>
          <WhyPanel
            rows={rows}
            shown={shown}
            causes={causes}
            reading={reading}
            filter={filter}
            loading={loading}
            room={room}
            finished={finished}
            why={why}
            onFilter={onFilter}
          />
          {alone ? null : (
            <div className="fleet-side">
              <OverTime {...chart} />
              <Most {...chart} />
            </div>
          )}
        </div>
      </div>
    </Shell>
  )
}
