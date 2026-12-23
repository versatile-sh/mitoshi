import { useMemo, type ReactNode } from 'react'
import { clearVariables, matchesRepo, useVariables } from '../../app/variables'
import { count, plural } from '../../lib/format'
import { useRoomForLists } from '../../lib/media'
import { nameOf } from '../../lib/repo'
import {
  Button,
  Cell,
  ErrorState,
  MultiSelect,
  Note,
  Page,
  SearchField,
  Skeleton,
  Toolbar,
  useFirstLoad,
} from '../../ui'
import { ROOM_ROWS } from '../fleet/room'
import { useHalt } from '../fleet/useHalt'
import { GuidedEmpty, NoFollowedRepos } from '../onboarding/empty'
import { useOverview } from '../overview/api'
import { useOpenPrsQuery } from './api'
import { someOf, type OpenPrs } from './derive'
import { authorsOf, isPrFiltered, listedPrs, noPrFilter, usePrFilter, type PrFilter } from './list'
import { needs, needText } from './needs'
import { NoOpenPrs } from './NoOpenPrs'
import { PrFigures } from './PrFigures'
import { PrsTable } from './PrsTable'
import { OPEN_PRS_LIMIT, type PrSummary } from './types'
import './prs.css'

type RowsProps = {
  open: OpenPrs
  listed: readonly PrSummary[]
  filter: PrFilter
  onRetry: () => void
  onFilter: (next: Partial<PrFilter>) => void
}

/** The pull requests that match, under what is missing from them. */
export const Rows = ({ open, listed, filter, onRetry, onFilter }: RowsProps) => (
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
        The pull requests of {someOf(open.unreachable.map(nameOf))} could not be loaded.
      </Note>
    ) : null}
    {open.truncated.length > 0 ? (
      <Note icon="info">
        Only the {OPEN_PRS_LIMIT} most recent pull requests of {someOf(open.truncated.map(nameOf))} are
        listed.
      </Note>
    ) : null}
    {listed.length > 0 ? (
      <PrsTable
        prs={listed}
        loaded={open.prs}
        sort={filter.sort}
        onSort={(sort) => onFilter({ sort })}
        showRepo
      />
    ) : open.prs.length > 0 ? (
      <GuidedEmpty
        title="No pull request matches"
        why={`None of the ${plural(open.prs.length, 'open pull request')} fits this search and these filters.`}
        action={{ kind: 'button', label: 'Clear the filters', onClick: () => onFilter(noPrFilter) }}
      />
    ) : (
      <NoOpenPrs gap={null} />
    )}
  </>
)

/** Every open pull request of the followed repositories: how many wait for what, then each one with what it needs next. */
export const FleetPrsPage = () => {
  const overview = useOverview()
  const { gap } = useHalt()
  const vars = useVariables()
  const room = useRoomForLists(ROOM_ROWS)
  const [filter, onFilter] = usePrFilter()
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
  const listed = useMemo(() => listedPrs(data?.prs ?? [], filter), [data, filter])
  const authors = useMemo(() => authorsOf(data?.prs ?? []), [data])
  const nothing = overview.data !== undefined && repos.length === 0
  const failed = (overview.isError && overview.data === undefined) || (isError && data === undefined)
  const waiting = useFirstLoad(!failed && !nothing && data === undefined, data !== undefined || nothing)
  const total = followed.reduce((n, r) => n + r.open_prs, 0)
  const meta = (): string | undefined => {
    if (!overview.data || nothing) return undefined
    if (data && isPrFiltered(filter))
      return `${count(listed.length)} of ${plural(data.prs.length, 'pull request')}`
    return `${plural(data?.prs.length ?? total, 'pull request')} in ${plural(repos.length, 'repository', 'repositories')}`
  }

  const body = (): ReactNode => {
    if (overview.isError && overview.data === undefined)
      return <ErrorState error={overview.error} onRetry={() => void overview.refetch()} />
    if (overview.data?.repos.length === 0) return <NoFollowedRepos />
    if (overview.data && followed.length === 0)
      return (
        <GuidedEmpty
          title="No repository matches the Repository filter"
          why="The filter at the top of the page leaves out every followed repository."
          action={{ kind: 'button', label: 'Clear the filter', onClick: clearVariables }}
        />
      )
    if (nothing) return <NoOpenPrs gap={gap} />
    if (isError && !data)
      return (
        <ErrorState
          error={error}
          repo={repos.length === 1 ? repos[0] : undefined}
          onRetry={() => void refetch()}
        />
      )
    if (waiting || !data) return <Skeleton lines={8} />
    return (
      <Rows open={data} listed={listed} filter={filter} onRetry={() => void refetch()} onFilter={onFilter} />
    )
  }

  return (
    <Page
      title="Pull requests"
      subtitle="What every open pull request of the followed repositories waits for."
      width="wide"
    >
      <div className="page-body fill-host">
        {overview.data?.repos.length === 0 || failed ? null : (
          <PrFigures prs={waiting ? undefined : (data?.prs ?? [])} />
        )}
        <div className={`panel-frame prs-frame${room ? '' : ' is-whole'}`}>
          <Cell
            id="fleet-prs"
            size={room ? 'fill' : 'grow'}
            body="list"
            stale={isError && data !== undefined}
            title="Open pull requests"
            info="A repository that fails to load is named above the list and does not hide the others. The state says what a pull request needs next: a fix, the end of its checks, a review, or only the merge."
            data={listed}
            meta={meta()}
            metaReserve="00 pull requests in 00 repositories"
            actions={
              nothing ? undefined : (
                <Toolbar>
                  <SearchField
                    label="Search pull requests"
                    placeholder="Search title, author or number"
                    value={filter.search}
                    onChange={(search) => onFilter({ search })}
                  />
                  <MultiSelect
                    label="State"
                    options={[...needs]}
                    labels={needText}
                    value={filter.needs}
                    onChange={(picked) => onFilter({ needs: needs.filter((n) => picked.includes(n)) })}
                  />
                  <MultiSelect
                    label="Author"
                    options={authors}
                    value={filter.authors}
                    onChange={(picked) => onFilter({ authors: picked })}
                  />
                </Toolbar>
              )
            }
          >
            {body()}
          </Cell>
        </div>
      </div>
    </Page>
  )
}
