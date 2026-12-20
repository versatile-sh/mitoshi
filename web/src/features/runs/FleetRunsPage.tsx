import { useMemo, useState, type ReactNode } from 'react'
import { poll, PENDING_POLL_MS, useRunsQuery, useSyncQuery } from '../../api/api'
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
import { haltOf, pausedLine } from '../fleet/budget'
import { useRepoList } from '../fleet/api'
import { useActiveOrg } from '../workspace/org'
import { filterRuns, FLEET_KEY, mergeRuns } from './filter'
import { RunsOutOfRange } from './RunsOutOfRange'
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

/** A repository holds the list behind a skeleton only while it has nothing to show: no answer yet, or no stored run and its first sync pending. */
export const slicePending = (runs: RunSummary[] | undefined, failed: unknown, unsynced: boolean): boolean =>
  (runs === undefined && failed === null) || (unsynced && (runs?.length ?? 0) === 0)

type GatherProps = {
  repos: string[]
  syncing: ReadonlySet<string>
  slices: RepoRuns[]
  children: (slices: RepoRuns[]) => ReactNode
}

const Gather = ({ repos, syncing, slices, children }: GatherProps) => {
  const [repo, ...rest] = repos
  const busy = slices.filter((s) => s.fetching).length
  const unsynced = repo !== undefined && syncing.has(repo)
  const query = useRunsQuery(
    { repo: repo ?? '' },
    { skip: repo === undefined || busy >= MAX_IN_FLIGHT, ...(unsynced ? poll(PENDING_POLL_MS) : {}) },
  )
  if (repo === undefined) return children(slices)
  const failed = query.isError && query.data === undefined ? query.error : null
  const slice: RepoRuns = {
    repo,
    runs: query.data ?? [],
    fetching: query.isLoading,
    pending: slicePending(query.data, failed, unsynced),
    failed,
    retry: () => void query.refetch(),
  }
  return (
    <Gather repos={rest} syncing={syncing} slices={[...slices, slice]}>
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
      ) : merged.length > 0 && scoped.length === 0 ? (
        <RunsOutOfRange runs={merged} now={now} />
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
  const { mode } = useConfig()
  const org = useActiveOrg()
  const all = useRepoList()
  const [watching, setWatching] = useState(true)
  const sync = useSyncQuery({ org }, { skip: mode === 'demo', ...(watching ? poll(PENDING_POLL_MS) : {}) })
  const anySyncing =
    sync.data === undefined ? sync.isLoading : sync.data.some((r) => r.syncing || r.stale !== undefined)
  if (anySyncing !== watching) setWatching(anySyncing)
  const dispatch = useAppDispatch()
  const { status, search } = useAppSelector((s) => selectRunFilter(s, FLEET_KEY))
  const vars = useVariables()
  const names = useMemo(() => all.filter((r) => matchesRepo(r, vars)), [all, vars])
  const syncing = useMemo(
    () =>
      sync.data === undefined
        ? new Set(sync.isLoading ? names : [])
        : new Set(sync.data.filter((r) => r.syncing && r.stored === 0).map((r) => r.repo)),
    [sync.data, sync.isLoading, names],
  )

  const body = (): ReactNode => {
    if (all.length === 0) return <NoFollowedRepos />
    if (names.length === 0)
      return (
        <GuidedEmpty
          title="No repository matches the variables"
          why="The repository variable excludes every followed repository."
          action={{ kind: 'button', label: 'Clear the variables', onClick: clearVariables }}
        />
      )
    const paused = haltOf(sync.data)
    return (
      <>
        {paused ? (
          <Note icon="alert" tone="warn">
            {pausedLine(paused)}
          </Note>
        ) : null}
        <Gather repos={names} syncing={syncing} slices={[]}>
          {(slices) => <Rows slices={slices} status={status} search={search} />}
        </Gather>
      </>
    )
  }

  return (
    <Page title="Runs" subtitle="Active runs first, then the most recent across repositories." width="wide">
      <div className="page-body fill-grid">
        <Cell
          id="fleet-runs"
          size="fill"
          title="Workflow runs"
          info="Recent runs of every followed repository in the selected time range. A repository that fails to load is named above the list and does not hide the others."
          meta={`${names.length} ${names.length === 1 ? 'repository' : 'repositories'}`}
          metaReserve="00 repositories"
          actions={
            <Toolbar>
              <SearchField
                label="Search runs"
                placeholder="Search runs or repositories"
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
