import { useRunsQuery } from '../../api/api'
import { useLiveRuns } from '../../api/live'
import { useConfig } from '../../app/config'
import { useAppDispatch, useAppSelector } from '../../app/hooks'
import { useTimeRange } from '../../app/range'
import { selectRunFilter, setRunFilter, type StatusFilter } from '../../app/uiSlice'
import { clearVariables, useVariables } from '../../app/variables'
import { RELATIVE_TICK_MS, useNow } from '../../lib/now'
import { Cell, ErrorState, SearchField, Segmented, Skeleton, Toolbar, useFirstLoad } from '../../ui'
import { scopeRuns } from '../fleet/derive'
import { GuidedEmpty, NoRuns } from '../onboarding/empty'
import { filterRuns } from './filter'
import { RunsTable } from './RunsTable'
import './runs.css'

const statusOptions: { value: StatusFilter; label: string }[] = [
  { value: 'all', label: 'All' },
  { value: 'running', label: 'Running' },
  { value: 'failed', label: 'Failed' },
  { value: 'success', label: 'Passed' },
]

/** Workflow runs of the open repository, live, with search and a status filter. */
export const RunsTab = ({ repo }: { repo: string }) => {
  const dispatch = useAppDispatch()
  const { mode } = useConfig()
  const { status: filter, search } = useAppSelector((s) => selectRunFilter(s, repo))
  const vars = useVariables()
  const time = useTimeRange()
  const now = useNow(RELATIVE_TICK_MS)
  const { data, isLoading, isError, error, refetch } = useRunsQuery({ repo }, { skip: !repo })
  const first = useFirstLoad(isLoading, data !== undefined)
  useLiveRuns(repo)
  const scoped = scopeRuns(data ?? [], { ...vars, repo: [] }, mode === 'demo' ? null : time, now)
  const runs = filterRuns(scoped, filter, search)
  const active = scoped.filter((r) => r.status !== 'completed').length

  return (
    <Cell
      id="runs"
      body="list"
      stale={isError && data !== undefined}
      size="flow"
      reason="The list is the content of its page, which scrolls."
      title="Workflow runs"
      info="Every run of this repository in the selected time range, newest first."
      data={runs}
      meta={data ? `${runs.length} of ${data.length} · ${active} running` : undefined}
      metaReserve="000 of 000 · 00 running"
      actions={
        <Toolbar>
          <SearchField
            label="Search runs"
            placeholder="Title, branch, workflow, actor"
            value={search}
            onChange={(v) => dispatch(setRunFilter({ repo, search: v }))}
          />
          <Segmented
            label="Status"
            value={filter}
            options={statusOptions}
            onChange={(v) => dispatch(setRunFilter({ repo, status: v }))}
          />
        </Toolbar>
      }
    >
      {first ? (
        <Skeleton lines={8} />
      ) : isError && data === undefined ? (
        <ErrorState error={error} onRetry={() => void refetch()} />
      ) : runs.length === 0 ? (
        data?.length ? (
          <GuidedEmpty
            title="No run matches the filters"
            why="No run in the selected time range fits this search, status and variables."
            action={{
              kind: 'button',
              label: 'Clear the filters',
              onClick: () => {
                dispatch(setRunFilter({ repo, search: '', status: 'all' }))
                clearVariables()
              },
            }}
          />
        ) : (
          <NoRuns repo={repo} />
        )
      ) : (
        <RunsTable runs={runs} />
      )}
    </Cell>
  )
}
