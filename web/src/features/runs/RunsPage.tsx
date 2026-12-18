import { useLiveRuns } from '../../api/live'
import { useRunsQuery } from '../../api/api'
import { useAppDispatch, useAppSelector } from '../../app/hooks'
import { setSearch, setStatusFilter, type StatusFilter } from '../../app/uiSlice'
import { Header, LivePill } from '../../shell/Header'
import { Cell, Empty, Icon, Segmented, Skeleton } from '../../ui'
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

export const RunsPage = ({ repo, repos, mode }: { repo: string; repos: string[]; mode: string }) => {
  const dispatch = useAppDispatch()
  const filter = useAppSelector((s) => s.ui.statusFilter)
  const search = useAppSelector((s) => s.ui.search)
  const { data, isLoading, isError } = useRunsQuery({ repo }, { skip: !repo })
  const live = useLiveRuns(repo)
  const runs = filterRuns(data ?? [], filter, search)
  const active = (data ?? []).filter((r) => r.status !== 'completed').length

  return (
    <>
      <Header
        crumbs={
          <>
            <span aria-current="page">{repo || 'no repository'}</span>
            {repos.length > 1 ? (
              <span className="crumb-alt">
                {repos
                  .filter((r) => r !== repo)
                  .map((r) => (
                    <a key={r} href={`#/runs/${r}`}>
                      {r}
                    </a>
                  ))}
              </span>
            ) : null}
          </>
        }
        live={<LivePill state={live} mode={mode} />}
      />
      <main className="page runs-page">
        <div className="runs-grid">
          <Cell
            id="runs"
            span="wide"
            title="Workflow runs"
            meta={data ? `${runs.length} of ${data.length} · ${active} running` : undefined}
            actions={
              <div className="toolbar">
                <label className="search">
                  <Icon name="search" />
                  <span className="visually-hidden">Search runs</span>
                  <input
                    type="search"
                    placeholder="Title, branch, workflow, actor"
                    value={search}
                    onChange={(e) => dispatch(setSearch(e.target.value))}
                  />
                </label>
                <Segmented
                  label="Status"
                  value={filter}
                  options={statusOptions}
                  onChange={(v) => dispatch(setStatusFilter(v))}
                />
              </div>
            }
          >
            {isLoading ? (
              <Skeleton lines={8} />
            ) : isError ? (
              <Empty title="Runs could not be loaded">
                Check the token and that the repository is readable, then reload.
              </Empty>
            ) : runs.length === 0 ? (
              <Empty title={data?.length ? 'No run matches the filters' : 'No runs yet'}>
                {data?.length
                  ? 'Clear the search or pick All.'
                  : 'Runs appear here as soon as a workflow starts.'}
              </Empty>
            ) : (
              <RunsTable runs={runs} />
            )}
          </Cell>
          <TrendPanel repo={repo} runs={data ?? []} />
        </div>
      </main>
    </>
  )
}
