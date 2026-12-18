import { useRunsQuery } from '../../api/api'
import { useLiveRuns } from '../../api/live'
import { useConfig } from '../../app/config'
import { useAppDispatch, useAppSelector } from '../../app/hooks'
import { timeLabel, useTimeRange } from '../../app/range'
import { href } from '../../app/route'
import { setSearch, setStatusFilter, type StatusFilter } from '../../app/uiSlice'
import { useVariables } from '../../app/variables'
import { useNow } from '../../lib/now'
import { Cell, Empty, ErrorState, Kbd, LinkButton, Page, SearchField, Segmented, Skeleton } from '../../ui'
import { scopeRuns } from '../fleet/derive'
import { filterRuns } from './filter'
import { RunsTable } from './RunsTable'
import { TrendPanel } from './TrendPanel'
import './runs.css'

const statusOptions: { value: StatusFilter; label: string }[] = [
  { value: 'all', label: 'All' },
  { value: 'running', label: 'Running' },
  { value: 'failed', label: 'Failed' },
  { value: 'success', label: 'Passed' },
]

const NoRepo = () => (
  <Page title="Pipelines" subtitle="Workflow runs of one repository.">
    <Cell id="runs-empty" title="Workflow runs">
      <Empty title="Pick a repository to see its pipelines">
        Use the repository switcher at the top of the sidebar, or press <Kbd>Ctrl</Kbd> <Kbd>K</Kbd> and type
        a name. Followed repositories come from the configuration.
      </Empty>
    </Cell>
  </Page>
)

export const RunsPage = ({ repo }: { repo: string }) => {
  const dispatch = useAppDispatch()
  const { mode } = useConfig()
  const filter = useAppSelector((s) => s.ui.statusFilter)
  const search = useAppSelector((s) => s.ui.search)
  const vars = useVariables()
  const time = useTimeRange()
  const now = useNow()
  const { data, isLoading, isError, error, refetch } = useRunsQuery({ repo }, { skip: !repo })
  useLiveRuns(repo)
  if (!repo) return <NoRepo />
  const scoped = scopeRuns(data ?? [], { ...vars, repo: [] }, mode === 'demo' ? null : time, now)
  const runs = filterRuns(scoped, filter, search)
  const active = scoped.filter((r) => r.status !== 'completed').length

  return (
    <Page
      title="Pipelines"
      subtitle={
        <>
          <span className="mono">{repo}</span>
          {mode === 'demo' ? null : `, ${timeLabel(time).toLowerCase()}`}
        </>
      }
      actions={
        <LinkButton href={href({ name: 'prs', repo })} icon="pr" label="Pull requests of this repository">
          Pull requests
        </LinkButton>
      }
      className="runs-page"
      fit
    >
      <div className="runs-grid">
        <Cell
          id="runs"
          span="wide"
          scroll
          title="Workflow runs"
          info="Every run of this repository in the selected time range, newest first."
          data={runs}
          meta={
            data ? (
              <span className="meta-count">{`${runs.length} of ${data.length} · ${active} running`}</span>
            ) : undefined
          }
        >
          <div className="runs-filters">
            <SearchField
              label="Search runs"
              placeholder="Title, branch, workflow, actor"
              value={search}
              onChange={(v) => dispatch(setSearch(v))}
            />
            <Segmented
              label="Status"
              value={filter}
              options={statusOptions}
              onChange={(v) => dispatch(setStatusFilter(v))}
            />
          </div>
          {isLoading ? (
            <div className="runs-state">
              <Skeleton lines={8} />
            </div>
          ) : isError ? (
            <div className="runs-state">
              <ErrorState error={error} onRetry={() => void refetch()} />
            </div>
          ) : runs.length === 0 ? (
            <div className="runs-state">
              <Empty title={data?.length ? 'No run matches the filters' : 'No runs yet'}>
                {data?.length
                  ? 'Clear the search, widen the time range or reset the variables above.'
                  : 'Runs appear here as soon as a workflow starts.'}
              </Empty>
            </div>
          ) : (
            <RunsTable runs={runs} />
          )}
        </Cell>
        <TrendPanel repo={repo} runs={scoped} />
      </div>
    </Page>
  )
}
