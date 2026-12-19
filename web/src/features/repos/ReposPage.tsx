import { useMemo, useState } from 'react'
import { clearVariables, useVariables, matchesRepo } from '../../app/variables'
import { Cell, ErrorState, Page, SearchField, Segmented, Skeleton, Table, Th, Toolbar } from '../../ui'
import { GuidedEmpty, NoFollowedRepos } from '../onboarding/empty'
import { useOverview } from '../overview/api'
import { filterRepos, healthCounts, type HealthFilter } from '../overview/derive'
import { RepoSummary } from './RepoSummary'
import { DEFAULT_REPO_SORT, sortRepos, toggleRepoSort, type RepoSort, type RepoSortKey } from './sort'
import './repos.css'

/** Followed repositories with health, activity and the last run of each. */
export const ReposPage = () => {
  const { data, isLoading, isError, error, refetch } = useOverview()
  const vars = useVariables()
  const [health, setHealth] = useState<HealthFilter>('all')
  const [search, setSearch] = useState('')
  const [sort, setSort] = useState<RepoSort>(DEFAULT_REPO_SORT)
  const head = (key: RepoSortKey) => ({
    sorted: sort.key === key ? sort.dir : null,
    onSort: () => setSort(toggleRepoSort(sort, key)),
  })
  const scoped = useMemo(() => (data?.repos ?? []).filter((r) => matchesRepo(r.repo, vars)), [data, vars])
  const counts = useMemo(() => healthCounts(scoped), [scoped])
  const rows = useMemo(
    () => sortRepos(filterRepos(scoped, health, search), sort),
    [scoped, health, search, sort],
  )
  const option = (value: HealthFilter, label: string) => ({ value, label: `${label} ${counts[value]}` })

  const body = () => {
    if (isLoading) return <Skeleton lines={6} />
    if (isError) return <ErrorState error={error} onRetry={() => void refetch()} />
    if (scoped.length === 0)
      return (data?.repos.length ?? 0) === 0 ? (
        <NoFollowedRepos />
      ) : (
        <GuidedEmpty
          title="No repository matches the Repository variable"
          why="The Repository variable in the variables bar excludes every followed repository."
          action={{ kind: 'button', label: 'Clear the variables', onClick: clearVariables }}
        />
      )
    if (rows.length === 0)
      return (
        <GuidedEmpty
          title="No repository matches"
          why="No followed repository fits this search and health filter."
          action={{
            kind: 'button',
            label: 'Clear the filters',
            onClick: () => {
              setSearch('')
              setHealth('all')
            },
          }}
        />
      )
    return (
      <Table className="rp-table" sticky stack>
        <thead>
          <tr>
            <Th className="col-main" {...head('repo')}>
              Repository
            </Th>
            <Th {...head('runs')}>Runs</Th>
            <Th num {...head('success')}>
              Success 7 d
            </Th>
            <Th num {...head('p50')}>
              p50
            </Th>
            <Th num {...head('prs')}>
              Open PRs
            </Th>
            <Th {...head('last')}>Last run</Th>
          </tr>
        </thead>
        <tbody>
          {rows.map((card) => (
            <RepoSummary key={card.repo} card={card} layout="row" />
          ))}
        </tbody>
      </Table>
    )
  }

  return (
    <Page
      title="Repositories"
      subtitle="Every repository this server follows, most recent activity first. Select one to open it."
      width="wide"
    >
      <div className="page-body">
        <Cell
          id="repos-table"
          size="flow"
          reason="The list is the content of its page, which scrolls."
          title="Followed repositories"
          info="Health, activity and the last run of each repository. Success is the share of finished runs that passed in 7 days; p50 is the median duration and how it moved against the week before."
          meta={data ? `${rows.length} of ${scoped.length}` : undefined}
          data={rows}
          actions={
            <Toolbar>
              <SearchField
                label="Search repositories"
                placeholder="Search repositories"
                value={search}
                onChange={setSearch}
              />
              <Segmented
                label="Filter by health"
                value={health}
                onChange={setHealth}
                options={[
                  option('all', 'All'),
                  option('failing', 'Failing'),
                  option('warn', 'Attention'),
                  option('ok', 'Healthy'),
                ]}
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
