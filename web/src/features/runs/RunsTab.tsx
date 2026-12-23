import { useMemo } from 'react'
import { useRunsQuery } from '../../api/api'
import { useLiveRuns } from '../../api/live'
import { useConfig } from '../../app/config'
import { useTimeRange } from '../../app/range'
import { activeCount, clearVariables, useVariables } from '../../app/variables'
import { plural } from '../../lib/format'
import { useMedia } from '../../lib/media'
import { RELATIVE_TICK_MS, useNow } from '../../lib/now'
import { Cell, ErrorState, SearchField, Segmented, Skeleton, Toolbar, useFirstLoad } from '../../ui'
import { scopeRuns } from '../fleet/derive'
import { NARROW_BAR } from '../fleet/room'
import { GuidedEmpty, NoRuns } from '../onboarding/empty'
import { countsOf, matchesSearch, matchesStatus, statusOptions } from './filter'
import { RunsOutOfRange } from './RunsOutOfRange'
import { RunsTable } from './RunsTable'
import { useRunsFilter } from './useRunsFilter'
import './runs.css'

/** Workflow runs of the open repository, live, with search and a status filter. */
export const RunsTab = ({ repo }: { repo: string }) => {
  const { mode } = useConfig()
  const { status: filter, search, setStatus, setSearch, clear } = useRunsFilter(repo)
  const variables = useVariables()
  const vars = useMemo(() => ({ ...variables, repo: [] }), [variables])
  const narrow = useMedia(NARROW_BAR)
  const time = useTimeRange()
  const now = useNow(RELATIVE_TICK_MS)
  const { data, isLoading, isError, error, refetch } = useRunsQuery({ repo }, { skip: !repo })
  const first = useFirstLoad(isLoading, data !== undefined)
  useLiveRuns(repo)
  const scoped = useMemo(
    () => scopeRuns(data ?? [], vars, mode === 'demo' ? null : time, now),
    [data, vars, mode, time, now],
  )
  const found = useMemo(() => scoped.filter((r) => matchesSearch(r, search)), [scoped, search])
  const runs = useMemo(() => found.filter((r) => matchesStatus(r, filter)), [found, filter])

  return (
    <Cell
      id="runs"
      body="list"
      stale={isError && data !== undefined}
      size="fill"
      title="Workflow runs"
      info="Every run of this repository in the selected time range, newest first."
      data={runs}
      meta={
        data
          ? `${found.length < scoped.length ? `${found.length} of ` : ''}${plural(scoped.length, 'run')}`
          : undefined
      }
      metaReserve="000 of 000 runs"
      actions={
        <Toolbar>
          <SearchField label="Search runs" placeholder="Search runs" value={search} onChange={setSearch} />
          <Segmented
            label="Status"
            value={filter}
            options={statusOptions(data ? countsOf(found) : undefined, narrow)}
            onChange={setStatus}
          />
        </Toolbar>
      }
    >
      {first ? (
        <Skeleton lines={8} />
      ) : isError && data === undefined ? (
        <ErrorState error={error} onRetry={() => void refetch()} />
      ) : runs.length === 0 ? (
        data?.length && scoped.length === 0 && activeCount(vars) === 0 ? (
          <RunsOutOfRange runs={data} now={now} />
        ) : data?.length ? (
          <GuidedEmpty
            title="No run matches the filters"
            why="No run in the selected time range fits this search, status and filters."
            action={{
              kind: 'button',
              label: 'Clear the filters',
              onClick: () => {
                clear()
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
