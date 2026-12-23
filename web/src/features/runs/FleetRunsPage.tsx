import { useMemo, type ReactNode } from 'react'
import { clearVariables, matchesRepo, useVariables } from '../../app/variables'
import { plural } from '../../lib/format'
import { useMedia } from '../../lib/media'
import { useNow } from '../../lib/now'
import type { RunSummary } from '../../model/types'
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
import { useFleetRuns } from '../fleet/api'
import { pausedLine } from '../fleet/budget'
import { NARROW_BAR } from '../fleet/room'
import { useHalt } from '../fleet/useHalt'
import { GuidedEmpty, NoFollowedRepos, routeAction } from '../onboarding/empty'
import { activeFirst, matchesSearch, matchesStatus, statusOptions } from './filter'
import { RunsOutOfRange } from './RunsOutOfRange'
import { RunsTable } from './RunsTable'
import { useRunsFilter } from './useRunsFilter'
import './runs.css'

type RowsProps = {
  waiting: boolean
  runs: readonly RunSummary[]
  inRange: number
  all: RunSummary[]
  unreachable: readonly string[]
  failure: unknown
  onRetry: () => void
  onClear: () => void
}

/** The runs of all repositories in one drawing: a skeleton until the last of them has answered, then the list, or why it is empty. */
export const Rows = ({ waiting, runs, inRange, all, unreachable, failure, onRetry, onClear }: RowsProps) => {
  const now = useNow(null)
  if (waiting) return <Skeleton lines={8} />
  if (failure !== null) return <ErrorState error={failure} onRetry={onRetry} />
  return (
    <>
      {unreachable.length > 0 ? (
        <Note
          icon="alert"
          tone="danger"
          action={
            <Button variant="ghost" onClick={onRetry}>
              Retry
            </Button>
          }
        >
          The runs of {unreachable.join(', ')} could not be loaded.
        </Note>
      ) : null}
      {runs.length > 0 ? (
        <RunsTable runs={runs} showRepo />
      ) : all.length > 0 && inRange === 0 ? (
        <RunsOutOfRange runs={all} now={now} />
      ) : all.length > 0 ? (
        <GuidedEmpty
          title="No run matches the filters"
          why="No run in the selected time range fits this search, status and variables."
          action={{ kind: 'button', label: 'Clear the filters', onClick: onClear }}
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
  const { data, repos, runs: inRange, all, unreachable, isLoading, isError, error, refetch } = useFleetRuns()
  const waiting = useFirstLoad(isLoading, data !== undefined)
  const { halt } = useHalt()
  const { status, search, setStatus, setSearch, clear } = useRunsFilter(null)
  const vars = useVariables()
  const narrow = useMedia(NARROW_BAR)
  const asked = useMemo(() => repos.filter((r) => matchesRepo(r, vars)), [repos, vars])
  const found = useMemo(() => activeFirst(inRange.filter((r) => matchesSearch(r, search))), [inRange, search])
  const runs = useMemo(() => found.filter((r) => matchesStatus(r, status)), [found, status])

  const body = (): ReactNode => {
    if (repos.length === 0) return <NoFollowedRepos />
    if (asked.length === 0)
      return (
        <GuidedEmpty
          title="No repository matches the variables"
          why="The repository variable excludes every followed repository."
          action={{ kind: 'button', label: 'Clear the variables', onClick: clearVariables }}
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
          runs={runs}
          inRange={inRange.length}
          all={all}
          unreachable={unreachable}
          failure={isError && data === undefined ? error : null}
          onRetry={() => void refetch()}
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
          stale={isError && data !== undefined}
          title="Workflow runs"
          info="Recent runs of every followed repository in the selected time range. A repository that fails to load is named above the list and does not hide the others."
          data={runs}
          meta={
            data
              ? found.length < inRange.length
                ? `${found.length} of ${plural(inRange.length, 'run')}`
                : `${plural(inRange.length, 'run')} in ${plural(asked.length, 'repository', 'repositories')}`
              : undefined
          }
          metaReserve="000 runs in 00 repositories"
          actions={
            <Toolbar>
              <SearchField
                label="Search runs"
                placeholder="Search runs or repositories"
                value={search}
                onChange={setSearch}
              />
              <Segmented
                label="Status"
                value={status}
                options={statusOptions(data ? found : undefined, narrow)}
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
