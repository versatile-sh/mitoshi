import { useMemo, type ReactNode } from 'react'
import { useRunsQuery } from '../../api/api'
import { useConfig } from '../../app/config'
import { useAppDispatch, useAppSelector } from '../../app/hooks'
import { useTimeRange } from '../../app/range'
import { selectRunFilter, setRunFilter, type StatusFilter } from '../../app/uiSlice'
import { clearVariables, matchesRepo, useVariables } from '../../app/variables'
import { RELATIVE_TICK_MS, useNow } from '../../lib/now'
import type { RunSummary } from '../../model/types'
import { Button, Cell, ErrorState, Note, Page, SearchField, Segmented, Skeleton, Toolbar } from '../../ui'
import { scopeRuns } from '../fleet/derive'
import { GuidedEmpty, NoFollowedRepos, routeAction } from '../onboarding/empty'
import { useOverview } from '../overview/api'
import { filterRuns, FLEET_KEY, mergeRuns } from './filter'
import { RunsTable } from './RunsTable'
import './runs.css'

const MAX_IN_FLIGHT = 6

const statusOptions: { value: StatusFilter; label: string }[] = [
  { value: 'all', label: 'All' },
  { value: 'running', label: 'Running' },
  { value: 'failed', label: 'Failed' },
  { value: 'success', label: 'Passed' },
]

type RepoRuns = {
  repo: string
  runs: RunSummary[]
  fetching: boolean
  pending: boolean
  failed: unknown
  retry: () => void
}

type GatherProps = { repos: string[]; slices: RepoRuns[]; children: (slices: RepoRuns[]) => ReactNode }

const Gather = ({ repos, slices, children }: GatherProps) => {
  const [repo, ...rest] = repos
  const busy = slices.filter((s) => s.fetching).length
  const query = useRunsQuery({ repo: repo ?? '' }, { skip: repo === undefined || busy >= MAX_IN_FLIGHT })
  if (repo === undefined) return children(slices)
  const failed = query.isError && query.data === undefined ? query.error : null
  const slice: RepoRuns = {
    repo,
    runs: query.data ?? [],
    fetching: query.isLoading,
    pending: query.data === undefined && failed === null,
    failed,
    retry: () => void query.refetch(),
  }
  return (
    <Gather repos={rest} slices={[...slices, slice]}>
      {children}
    </Gather>
  )
}

type RowsProps = { slices: RepoRuns[]; status: StatusFilter; search: string }

/** The merged runs of the repositories, held behind a skeleton until every repository has answered. */
export const Rows = ({ slices, status, search }: RowsProps) => {
  const dispatch = useAppDispatch()
  const { mode } = useConfig()
  const vars = useVariables()
  const time = useTimeRange()
  const now = useNow(RELATIVE_TICK_MS)
  const merged = useMemo(() => mergeRuns(slices.map((s) => s.runs)), [slices])
  const scoped = scopeRuns(merged, { ...vars, repo: [] }, mode === 'demo' ? null : time, now)
  const rows = filterRuns(scoped, status, search)
  const failed = slices.filter((s) => s.failed !== null)
  const waiting = slices.some((s) => s.pending)

  return (
    <>
      {!waiting && failed.length > 0 && failed.length < slices.length ? (
        <Note
          icon="alert"
          tone="danger"
          action={
            <Button variant="ghost" onClick={() => failed.forEach((s) => s.retry())}>
              Retry
            </Button>
          }
        >
          {failed.length === 1 ? 'Runs of ' : `Runs of ${failed.length} repositories could not be loaded: `}
          {failed.map((s) => s.repo).join(', ')}
          {failed.length === 1 ? ' could not be loaded.' : '.'}
        </Note>
      ) : null}
      {waiting ? (
        <Skeleton lines={8} />
      ) : rows.length > 0 ? (
        <RunsTable runs={rows} showRepo />
      ) : failed.length === slices.length && slices.length > 0 ? (
        <ErrorState error={failed[0]?.failed} onRetry={() => failed.forEach((s) => s.retry())} />
      ) : merged.length > 0 ? (
        <GuidedEmpty
          title="No run matches the filters"
          why="No run in the selected time range fits this search, status and variables."
          action={{
            kind: 'button',
            label: 'Clear the filters',
            onClick: () => {
              dispatch(setRunFilter({ repo: FLEET_KEY, search: '', status: 'all' }))
              clearVariables()
            },
          }}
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
  const { data, isLoading, isError, error, refetch } = useOverview()
  const dispatch = useAppDispatch()
  const { status, search } = useAppSelector((s) => selectRunFilter(s, FLEET_KEY))
  const vars = useVariables()
  const followed = useMemo(() => (data?.repos ?? []).filter((r) => matchesRepo(r.repo, vars)), [data, vars])
  const names = useMemo(() => followed.map((r) => r.repo), [followed])

  const body = (): ReactNode => {
    if (isLoading) return <Skeleton lines={8} />
    if (isError && data === undefined) return <ErrorState error={error} onRetry={() => void refetch()} />
    if ((data?.repos.length ?? 0) === 0) return <NoFollowedRepos />
    if (names.length === 0)
      return (
        <GuidedEmpty
          title="No repository matches the variables"
          why="The repository variable excludes every followed repository."
          action={{ kind: 'button', label: 'Clear the variables', onClick: clearVariables }}
        />
      )
    return (
      <Gather repos={names} slices={[]}>
        {(slices) => <Rows slices={slices} status={status} search={search} />}
      </Gather>
    )
  }

  return (
    <Page
      title="Pipelines"
      subtitle="Recent workflow runs across the repositories this server follows, running first, then newest."
      width="wide"
    >
      <div className="page-body">
        <Cell
          id="fleet-runs"
          size="flow"
          reason="The list is the content of its page, which scrolls."
          title="Workflow runs"
          info="Recent runs of every followed repository in the selected time range. A repository that fails to load is named above the list and does not hide the others."
          meta={data ? `${names.length} ${names.length === 1 ? 'repository' : 'repositories'}` : undefined}
          metaReserve="00 repositories"
          actions={
            <Toolbar>
              <SearchField
                label="Search runs"
                placeholder="Title, repository, branch, workflow, actor"
                value={search}
                onChange={(v) => dispatch(setRunFilter({ repo: FLEET_KEY, search: v }))}
              />
              <Segmented
                label="Status"
                value={status}
                options={statusOptions}
                onChange={(v) => dispatch(setRunFilter({ repo: FLEET_KEY, status: v }))}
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
