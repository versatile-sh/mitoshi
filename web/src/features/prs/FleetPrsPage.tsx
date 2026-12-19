import { useMemo, useState, type ReactNode } from 'react'
import { matchesRepo, useVariables } from '../../app/variables'
import { Button, Cell, ErrorState, Note, Page, SearchField, Skeleton, Toolbar } from '../../ui'
import { GuidedEmpty, NoFollowedRepos, routeAction } from '../onboarding/empty'
import type { EmptyGap } from '../fleet/budget'
import { useHalt } from '../fleet/useHalt'
import { useOverview } from '../overview/api'
import { useOpenPrsQuery } from './api'
import { isTruncatedOpen, mergeOpenPrs, searchPrs } from './derive'
import { PrsTable } from './PrsTable'
import type { PrSummary } from './types'
import './prs.css'

const MAX_IN_FLIGHT = 6

export type RepoPrs = {
  repo: string
  prs: PrSummary[]
  fetching: boolean
  pending: boolean
  failed: unknown
  retry: () => void
}

type GatherProps = { repos: string[]; slices: RepoPrs[]; children: (slices: RepoPrs[]) => ReactNode }

const Gather = ({ repos, slices, children }: GatherProps) => {
  const [repo, ...rest] = repos
  const busy = slices.filter((s) => s.fetching).length
  const query = useOpenPrsQuery({ repo: repo ?? '' }, { skip: repo === undefined || busy >= MAX_IN_FLIGHT })
  if (repo === undefined) return children(slices)
  const failed = query.isError && query.data === undefined ? query.error : null
  const slice: RepoPrs = {
    repo,
    prs: query.data ?? [],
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

type RowsProps = { slices: RepoPrs[]; search: string; onClear: () => void }

const Rows = ({ slices, search, onClear }: RowsProps) => {
  const merged = mergeOpenPrs(slices.map((s) => s.prs))
  const rows = searchPrs(merged, search)
  const truncated = new Set(slices.filter((s) => isTruncatedOpen(s.prs.length)).map((s) => s.repo))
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
          {failed.length === 1
            ? 'Pull requests of '
            : `Pull requests of ${failed.length} repositories could not be loaded: `}
          {failed.map((s) => s.repo).join(', ')}
          {failed.length === 1 ? ' could not be loaded.' : '.'}
        </Note>
      ) : null}
      {waiting ? (
        <Skeleton lines={8} />
      ) : rows.length > 0 ? (
        <PrsTable prs={rows} showRepo truncated={truncated} />
      ) : failed.length === slices.length && slices.length > 0 ? (
        <ErrorState error={failed[0]?.failed} onRetry={() => failed.forEach((s) => s.retry())} />
      ) : merged.length > 0 ? (
        <GuidedEmpty
          title="No pull request matches"
          why="No open pull request fits this search."
          action={{ kind: 'button', label: 'Clear the search', onClick: onClear }}
        />
      ) : (
        <GuidedEmpty
          title="No open pull requests"
          why="Nothing is waiting on checks or review in the followed repositories."
          action={routeAction({ name: 'repos' }, 'Open the repositories')}
        />
      )}
    </>
  )
}

export const NoOpenPrs = ({ gap }: { gap: EmptyGap | null }) => (
  <GuidedEmpty
    title={gap?.title ?? 'No open pull requests'}
    why={gap?.why ?? 'Nothing is waiting on checks or review in the followed repositories.'}
    action={routeAction({ name: 'repos' }, 'Open the repositories')}
  />
)

/** Every open pull request of the followed repositories in one list, most recently updated first. */
export const FleetPrsPage = () => {
  const { data, isLoading, isError, error, refetch } = useOverview()
  const { gap } = useHalt()
  const vars = useVariables()
  const [search, setSearch] = useState('')
  const followed = useMemo(() => (data?.repos ?? []).filter((r) => matchesRepo(r.repo, vars)), [data, vars])
  const withPrs = useMemo(() => followed.filter((r) => r.open_prs > 0).map((r) => r.repo), [followed])
  const open = followed.reduce((n, r) => n + r.open_prs, 0)

  const body = (): ReactNode => {
    if (isLoading) return <Skeleton lines={8} />
    if (isError && data === undefined) return <ErrorState error={error} onRetry={() => void refetch()} />
    if ((data?.repos.length ?? 0) === 0) return <NoFollowedRepos />
    if (withPrs.length === 0) return <NoOpenPrs gap={gap} />
    return (
      <Gather repos={withPrs} slices={[]}>
        {(slices) => <Rows slices={slices} search={search} onClear={() => setSearch('')} />}
      </Gather>
    )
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
          size="flow"
          reason="The list is the content of its page, which scrolls."
          title="Open pull requests"
          info="Open pull requests of every followed repository with the state of their checks. A repository that fails to load is named above the list and does not hide the others."
          meta={
            data
              ? `${open} in ${followed.length} ${followed.length === 1 ? 'repository' : 'repositories'}`
              : undefined
          }
          metaReserve="00 in 00 repositories"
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
