import { useMemo, useState, type ReactNode } from 'react'
import { matchesRepo, useVariables } from '../../app/variables'
import { plural } from '../../lib/format'
import { Button, Cell, ErrorState, Note, Page, SearchField, Skeleton, Toolbar } from '../../ui'
import { GuidedEmpty, NoFollowedRepos, routeAction } from '../onboarding/empty'
import type { EmptyGap } from '../fleet/budget'
import { useHalt } from '../fleet/useHalt'
import { useOverview } from '../overview/api'
import { useOpenPrsQuery } from './api'
import { searchPrs, type OpenPrs } from './derive'
import { PrsTable } from './PrsTable'
import { OPEN_PRS_LIMIT, type PrSummary } from './types'
import './prs.css'

type RowsProps = {
  open: OpenPrs
  found: readonly PrSummary[]
  onRetry: () => void
  onClear: () => void
}

/** The pull requests that match, under what is missing from them. */
export const Rows = ({ open, found, onRetry, onClear }: RowsProps) => (
  <>
    {open.unreachable.length > 0 ? (
      <Note
        icon="alert"
        tone="danger"
        action={
          <Button variant="ghost" onClick={onRetry}>
            Retry
          </Button>
        }
      >
        The pull requests of {open.unreachable.join(', ')} could not be loaded.
      </Note>
    ) : null}
    {open.truncated.length > 0 ? (
      <Note icon="info">
        Only the {OPEN_PRS_LIMIT} most recent pull requests of {open.truncated.join(', ')} are listed.
      </Note>
    ) : null}
    {found.length > 0 ? (
      <PrsTable prs={found} showRepo />
    ) : open.prs.length > 0 ? (
      <GuidedEmpty
        title="No pull request matches"
        why="No open pull request fits this search."
        action={{ kind: 'button', label: 'Clear the search', onClick: onClear }}
      />
    ) : (
      <NoOpenPrs gap={null} />
    )}
  </>
)

export const NoOpenPrs = ({ gap }: { gap: EmptyGap | null }) => (
  <GuidedEmpty
    title={gap?.title ?? 'No open pull requests'}
    why={gap?.why ?? 'Nothing is waiting on checks or review in the followed repositories.'}
    action={routeAction({ name: 'repos' }, 'Open the repositories')}
  />
)

/** Every open pull request of the followed repositories in one list, most recently updated first. */
export const FleetPrsPage = () => {
  const overview = useOverview()
  const { gap } = useHalt()
  const vars = useVariables()
  const [search, setSearch] = useState('')
  const followed = useMemo(
    () => (overview.data?.repos ?? []).filter((r) => matchesRepo(r.repo, vars)),
    [overview.data, vars],
  )
  const repos = useMemo(
    () =>
      followed
        .filter((r) => r.open_prs > 0)
        .map((r) => r.repo)
        .toSorted(),
    [followed],
  )
  const { data, isError, error, refetch } = useOpenPrsQuery({ repos }, { skip: repos.length === 0 })
  const found = useMemo(() => searchPrs(data?.prs ?? [], search), [data, search])
  const total = followed.reduce((n, r) => n + r.open_prs, 0)
  const nothing = overview.data !== undefined && repos.length === 0

  const body = (): ReactNode => {
    if (overview.isError && overview.data === undefined)
      return <ErrorState error={overview.error} onRetry={() => void overview.refetch()} />
    if (overview.data?.repos.length === 0) return <NoFollowedRepos />
    if (nothing) return <NoOpenPrs gap={gap} />
    if (data)
      return <Rows open={data} found={found} onRetry={() => void refetch()} onClear={() => setSearch('')} />
    if (isError) return <ErrorState error={error} onRetry={() => void refetch()} />
    return <Skeleton lines={8} />
  }

  return (
    <Page
      title="Pull requests"
      subtitle="Every open pull request across the repositories this server follows, most recently updated first."
      width="wide"
    >
      <div className="page-body">
        <Cell
          id="fleet-prs"
          size="fill"
          body="list"
          stale={isError && data !== undefined}
          title="Open pull requests"
          info="Open pull requests of every followed repository with the state of their checks. A repository that fails to load is named above the list and does not hide the others."
          data={found}
          meta={
            data && found.length < data.prs.length
              ? `${found.length} of ${plural(total, 'pull request')}`
              : overview.data
                ? `${plural(total, 'pull request')} in ${plural(followed.length, 'repository', 'repositories')}`
                : undefined
          }
          metaReserve="00 pull requests in 00 repositories"
          actions={
            <Toolbar>
              <SearchField
                label="Search pull requests"
                placeholder="Search title, repository or author"
                value={search}
                onChange={setSearch}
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
