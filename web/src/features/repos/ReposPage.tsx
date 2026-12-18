import { useMemo, useState } from 'react'
import { useVariables, matchesRepo } from '../../app/variables'
import { Cell, Empty, ErrorState, Page, SearchField, Segmented, Skeleton } from '../../ui'
import { useOverview } from '../overview/api'
import { filterRepos, healthCounts, type HealthFilter } from '../overview/derive'
import { RepoRow } from './RepoRow'
import '../scope/fit.css'
import './repos.css'

const head = (label: string, className?: string) => (
  <th scope="col" className={className}>
    {label}
  </th>
)

const Guidance = () => (
  <Empty title="No repository followed yet">
    <p>
      Follow one by starting the server with <code>mitoshi serve --repo owner/name</code>. Repeat{' '}
      <code>--repo</code> for more.
    </p>
  </Empty>
)

/** Followed repositories with health, activity and the last run of each. */
export const ReposPage = () => {
  const { data, isLoading, isError, error, refetch } = useOverview()
  const vars = useVariables()
  const [health, setHealth] = useState<HealthFilter>('all')
  const [search, setSearch] = useState('')
  const scoped = useMemo(() => (data?.repos ?? []).filter((r) => matchesRepo(r.repo, vars)), [data, vars])
  const counts = useMemo(() => healthCounts(scoped), [scoped])
  const rows = useMemo(() => filterRepos(scoped, health, search), [scoped, health, search])
  const option = (value: HealthFilter, label: string) => ({ value, label: `${label} ${counts[value]}` })

  const body = () => {
    if (isLoading) return <Skeleton lines={6} />
    if (isError) return <ErrorState error={error} onRetry={() => void refetch()} />
    if (scoped.length === 0)
      return (data?.repos.length ?? 0) === 0 ? (
        <Guidance />
      ) : (
        <Empty title="No repository matches the Repository variable">
          Clear it in the variables bar to see every followed repository.
        </Empty>
      )
    if (rows.length === 0)
      return <Empty title="No repository matches">Clear the search or pick another health.</Empty>
    return (
      <div className="dt-wrap">
        <table className="dt rp-table">
          <thead>
            <tr>
              <th scope="col" className="rp-pin-cell">
                <span className="visually-hidden">Pin</span>
              </th>
              {head('Repository')}
              {head('Health')}
              {head('Runs')}
              {head('Success 7 d', 'col-num')}
              {head('p50', 'col-num')}
              {head('Open PRs', 'col-num')}
              {head('Last run')}
            </tr>
          </thead>
          <tbody>
            {rows.map((card) => (
              <RepoRow key={card.repo} card={card} />
            ))}
          </tbody>
        </table>
      </div>
    )
  }

  return (
    <Page
      title="Repositories"
      subtitle="Every repository this server follows, worst health first. Select one to open it."
      width="wide"
      className="fit"
    >
      <div className="fit-body">
        <Cell
          id="repos-table"
          scroll
          title="Followed repositories"
          info="Health, activity and the last run of each repository. Success is the share of finished runs that passed in 7 days; p50 is the median duration and how it moved against the week before."
          meta={data ? `${rows.length} of ${scoped.length}` : undefined}
          data={rows}
          actions={
            <div className="rp-toolbar">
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
            </div>
          }
        >
          {body()}
        </Cell>
      </div>
    </Page>
  )
}
