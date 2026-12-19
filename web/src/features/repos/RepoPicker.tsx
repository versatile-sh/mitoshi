import { useMemo, useState } from 'react'
import { useAppSelector } from '../../app/hooks'
import { clearVariables, matchesRepo, useVariables } from '../../app/variables'
import { href, type PickTab } from '../../app/route'
import { relative } from '../../lib/format'
import { useNow } from '../../lib/now'
import {
  Badge,
  Cell,
  ErrorState,
  Page,
  RepoName,
  RouteLink,
  SearchField,
  Skeleton,
  Table,
  Th,
} from '../../ui'
import { navItem } from '../../shell/nav'
import { RepoMark } from '../fleet/RepoMark'
import { GuidedEmpty, NoFollowedRepos } from '../onboarding/empty'
import { useOverview } from '../overview/api'
import { filterRepos } from '../overview/derive'
import { HealthDot } from './RepoHealth'
import { DEFAULT_REPO_SORT, sortRepos } from './sort'
import './repos.css'

/** The step before a repository page: lists the followed repositories, most recent first, and opens the chosen one on the tab. */
export const RepoPicker = ({ tab }: { tab: PickTab }) => {
  const { data, isLoading, isError, error, refetch } = useOverview()
  const vars = useVariables()
  const remembered = useAppSelector((s) => s.ui.repo)
  const now = useNow(60_000)
  const [search, setSearch] = useState('')
  const item = navItem(tab)
  const label = item?.label ?? tab
  const scoped = useMemo(() => (data?.repos ?? []).filter((r) => matchesRepo(r.repo, vars)), [data, vars])
  const rows = useMemo(
    () => sortRepos(filterRepos(scoped, 'all', search), DEFAULT_REPO_SORT),
    [scoped, search],
  )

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
          why="No followed repository fits this search."
          action={{ kind: 'button', label: 'Clear the search', onClick: () => setSearch('') }}
        />
      )
    return (
      <Table className="rp-table" stack>
        <thead>
          <tr>
            <Th className="col-main">Repository</Th>
            <Th>Last run</Th>
          </tr>
        </thead>
        <tbody>
          {rows.map((card) => (
            <tr key={card.repo}>
              <td className="col-main">
                <span className="dt-name rp-name">
                  <RepoMark repo={card.repo} size="sm" />
                  <HealthDot health={card.health} />
                  <RouteLink
                    className="rp-repo"
                    to={href({ name: 'repo', repo: card.repo, tab })}
                    title={card.repo}
                  >
                    <RepoName repo={card.repo} />
                  </RouteLink>
                  {card.repo === remembered ? <Badge tone="neutral">Last opened</Badge> : null}
                </span>
              </td>
              <td className="muted mono">
                {card.last_run ? relative(card.last_run.created_at, now) : 'No runs yet'}
              </td>
            </tr>
          ))}
        </tbody>
      </Table>
    )
  }

  return (
    <Page title={label} subtitle={`${item?.description ?? ''} Choose a repository to open it.`} width="wide">
      <div className="page-body">
        <Cell
          id="repo-picker"
          scroll
          title="Choose a repository"
          info="Pick the repository to analyze. Nothing opens until you choose one; the list shows the most recent activity first."
          meta={data ? `${rows.length} of ${scoped.length}` : undefined}
          actions={
            <SearchField
              label="Search repositories"
              placeholder="Search repositories"
              value={search}
              onChange={setSearch}
            />
          }
        >
          {body()}
        </Cell>
      </div>
    </Page>
  )
}
