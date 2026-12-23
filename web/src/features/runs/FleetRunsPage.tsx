import type { ReactNode } from 'react'
import { useOnlyRepo } from '../../app/pageFilters'
import { inTimeRange, useTimeRange } from '../../app/range'
import { activeCount, clearVariables, useVariables } from '../../app/variables'
import { count, plural } from '../../lib/format'
import { useMedia } from '../../lib/media'
import { useNow } from '../../lib/now'
import {
  Button,
  Cell,
  ErrorState,
  Note,
  Page,
  SearchField,
  Segmented,
  Skeleton,
  Toolbar,
  useFirstLoad,
} from '../../ui'
import { useRepoList, useRunsPage } from '../fleet/api'
import { pausedLine } from '../fleet/budget'
import { useIdleRepos } from '../fleet/firstRead'
import { NARROW_BAR } from '../fleet/room'
import type { RunsPage } from '../fleet/runsPage'
import { useHalt } from '../fleet/useHalt'
import { GuidedEmpty, NeverRan, NoFollowedRepos, routeAction, type EmptyAction } from '../onboarding/empty'
import { statusOptions } from './filter'
import { RunsOutOfRange } from './RunsOutOfRange'
import { RunsTable } from './RunsTable'
import { useRunsFilter } from './useRunsFilter'
import './runs.css'

const repositories = (n: number): string => plural(n, 'repository', 'repositories')

/** What the end of the list says of the runs that are not in it: past the most a list holds, and of the repositories that ran more than the server keeps. Empty when every run is there. */
export const leftOut = ({ runs, total, cut, kept }: RunsPage): string[] => [
  ...(total > runs.length
    ? [
        `The first ${count(runs.length)} of ${count(total)} runs are shown. Search or filter to reach the rest.`,
      ]
    : []),
  ...(cut > 0
    ? [
        `${repositories(cut)} ran more in this range than the newest ${kept} runs that are kept at hand, so older runs are missing here.`,
      ]
    : []),
]

type RowsProps = {
  waiting: boolean
  page: RunsPage | undefined
  missing: number
  beyond: number
  filtered: boolean
  failure: unknown
  onMore: () => void
  onRetry: () => void
  onClear: () => void
}

/** The runs of all repositories in one drawing: a skeleton until they are there, then the list, or why it is empty. */
export const Rows = ({
  waiting,
  page,
  missing,
  beyond,
  filtered,
  failure,
  onMore,
  onRetry,
  onClear,
}: RowsProps) => {
  const now = useNow(null)
  const time = useTimeRange()
  const idle = useIdleRepos()
  const only = useOnlyRepo() ?? undefined
  const clear: EmptyAction = { kind: 'button', label: 'Clear the filters', onClick: onClear }
  if (waiting) return <Skeleton lines={8} />
  if (failure !== null || !page) return <ErrorState error={failure} repo={only} onRetry={onRetry} />
  const { runs, newest, in_range: inRange } = page
  const ends = beyond > 0 ? [] : leftOut(page)
  return (
    <>
      {missing > 0 ? (
        <Note
          icon="alert"
          tone="danger"
          action={
            <Button variant="ghost" onClick={onRetry}>
              Retry
            </Button>
          }
        >
          The runs of {repositories(missing)} could not be read just now.
        </Note>
      ) : null}
      {runs.length > 0 ? (
        <>
          <RunsTable runs={runs} showRepo beyond={beyond} onMore={onMore} />
          {ends.length > 0 ? <p className="runs-end muted">{ends.join(' ')}</p> : null}
        </>
      ) : idle ? (
        <NeverRan repos={idle} clear={filtered ? clear : null} />
      ) : newest !== null && inRange === 0 && !inTimeRange(newest, time, now) ? (
        <RunsOutOfRange runs={[{ created_at: newest }]} now={now} />
      ) : newest !== null ? (
        <GuidedEmpty
          title="No run matches the filters"
          why="No run in the selected time range fits this search, status and filters."
          action={clear}
        />
      ) : (
        <GuidedEmpty
          title="No runs yet"
          why="GitHub reported no workflow runs for the followed repositories. Push a commit or re-run a workflow and the run appears here."
          action={routeAction({ name: 'repos' }, 'Open the repositories')}
        />
      )}
    </>
  )
}

/** Recent workflow runs of every followed repository in one list, running first, then newest first. */
export const FleetRunsPage = () => {
  const { halt } = useHalt()
  const { status, search, setStatus, setSearch, clear } = useRunsFilter(null)
  const followed = useRepoList().length
  const filtered = activeCount(useVariables()) > 0
  const { page, asked, covered, missing, beyond, more, isLoading, isStale, isSwapping, failure, retry } =
    useRunsPage(status, search)
  const waiting = useFirstLoad(isLoading, page !== undefined)
  const narrow = useMedia(NARROW_BAR)

  const body = (): ReactNode => {
    if (followed === 0) return <NoFollowedRepos />
    if (asked === 0)
      return (
        <GuidedEmpty
          title="No repository matches the filters"
          why="The repository filter leaves out every followed repository."
          action={{ kind: 'button', label: 'Clear the filters', onClick: clearVariables }}
        />
      )
    return (
      <>
        {halt ? (
          <Note icon="alert" tone="warn">
            {pausedLine(halt)}
          </Note>
        ) : null}
        <Rows
          waiting={waiting}
          page={page}
          missing={missing}
          beyond={beyond}
          filtered={filtered}
          failure={failure}
          onMore={more}
          onRetry={retry}
          onClear={() => {
            clear()
            clearVariables()
          }}
        />
      </>
    )
  }

  return (
    <Page title="Runs" subtitle="Active runs first, then the most recent across repositories." width="wide">
      <div className="page-body fill-grid">
        <Cell
          id="fleet-runs"
          body="list"
          size="fill"
          stale={isStale}
          busy={isSwapping}
          title="Workflow runs"
          info="Recent runs of every followed repository in the selected time range. The end of the list says which older runs are missing, if any are."
          data={page?.runs ?? []}
          meta={
            page
              ? page.found < page.in_range
                ? `${count(page.found)} of ${plural(page.in_range, 'run')}`
                : `${plural(page.in_range, 'run')} in ${repositories(covered)}`
              : undefined
          }
          metaReserve="000 runs in 00 repositories"
          actions={
            <Toolbar>
              <SearchField
                label="Search runs"
                placeholder="Search runs"
                value={search}
                onChange={setSearch}
              />
              <Segmented
                label="Status"
                value={status}
                options={statusOptions(page, narrow)}
                onChange={setStatus}
              />
            </Toolbar>
          }
        >
          {body()}
        </Cell>
      </div>
    </Page>
  )
}
