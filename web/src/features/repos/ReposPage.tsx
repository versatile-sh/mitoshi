import { useMemo, useState } from 'react'
import { useVariables, matchesRepo } from '../../app/variables'
import { useCaughtUp } from '../../app/route'
import { count, pct, relative, signedPct } from '../../lib/format'
import { useRoomForLists } from '../../lib/media'
import { RELATIVE_TICK_MS, useNow } from '../../lib/now'
import { failedOf, RATE_COUNTS, ratesOf } from '../../lib/rates'
import { nameOf } from '../../lib/repo'
import { sum } from '../../lib/stats'
import { Button, Cell, ErrorState, Page, Stat, StatGrid, useFirstLoad } from '../../ui'
import { saveCsv } from '../fleet/csv'
import { ROOM_ROWS } from '../fleet/room'
import { usePlaceQuery } from '../fleet/usePlaceQuery'
import { useOverview } from '../overview/api'
import type { RepoCardData } from '../overview/types'
import {
  isRepoFiltered,
  listedRepos,
  readRepoFilter,
  reposCsv,
  WORST_FIRST,
  writeRepoFilter,
  type RepoFilter,
} from './fleetRepos'
import { changeOf, isSlower } from './history'
import { shortName } from './longName'
import { knownRepos } from './RepoCharts'
import { RepoList } from './RepoList'
import { SomeNames } from './SomeNames'
import { sortRepos } from './sort'
import '../fleet/fleetPage.css'
import '../insights/insights.css'
import './fleetRepos.css'

const ALL_GREEN = 'Every default branch is green'

type FiguresProps = { cards: RepoCardData[]; loading: boolean }

/** How many repositories are broken, need a look and get slower, and how often runs fail. */
export const Figures = ({ cards, loading }: FiguresProps) => {
  const now = useNow(RELATIVE_TICK_MS)
  const worst = useMemo(() => sortRepos(cards, WORST_FIRST), [cards])
  const failing = worst.filter((c) => c.health === 'failing')
  const warn = worst.filter((c) => c.health === 'warn')
  const slower = useMemo(
    () => sortRepos(cards, { key: 'trend', dir: 'desc' }).filter((c) => isSlower(c.history)),
    [cards],
  )
  const known = useMemo(() => knownRepos(cards), [cards])
  const failed = sum(known.map((k) => k.failed))
  const rates = ratesOf(sum(known.map((k) => k.finished)) - failed, failed)
  const unread = cards.filter((c) => c.unread).length
  const quiet = loading
    ? ''
    : unread > 0
      ? `${count(unread)} of ${count(cards.length)} not read yet`
      : cards.some((c) => c.reason)
        ? ALL_GREEN
        : 'No finished run to judge'
  const first = failing[0]
  const most = slower[0]
  const since = first?.reason?.since
  return (
    <StatGrid>
      <Stat
        id="repos-failing"
        title="Failing"
        info="Repositories with a workflow whose newest finished run on the default branch failed. Scheduled runs count; pull requests do not."
        {...(loading ? {} : { value: count(failing.length) })}
        tone={failing.length > 0 ? 'danger' : quiet === ALL_GREEN ? 'ok' : 'neutral'}
        {...(first ? { drill: { to: '/repos?health=failing', label: 'List the failing repositories' } } : {})}
        sub={
          first ? (
            failing.length === 1 && since ? (
              `${shortName(nameOf(first.repo))} broke ${relative(since, now)}`
            ) : (
              <SomeNames cards={failing} />
            )
          ) : (
            quiet
          )
        }
      />
      <Stat
        id="repos-attention"
        title="Need attention"
        info="Green now, but something failed on the default branch in the last 24 hours, or fewer than 80% of its runs passed in 7 days."
        {...(loading ? {} : { value: count(warn.length) })}
        tone={warn.length > 0 ? 'warn' : 'neutral'}
        {...(warn.length > 0
          ? { drill: { to: '/repos?health=warn', label: 'List the repositories that need attention' } }
          : {})}
        sub={
          loading ? (
            ''
          ) : warn.length > 0 ? (
            <SomeNames cards={warn} />
          ) : failing.length > 0 ? (
            'No other one'
          ) : (
            'Nothing failed lately'
          )
        }
      />
      <Stat
        id="repos-slower"
        title="Getting slower"
        info="Repositories whose main workflow, the one that takes most of the run time, got at least 10% and 10 seconds slower: the usual time of the newer half of its runs in the range against that of the older half."
        {...(loading ? {} : { value: count(slower.length) })}
        tone={slower.length > 0 ? 'warn' : 'neutral'}
        {...(most ? { drill: { to: '/repos?slower=1', label: 'List the slower repositories' } } : {})}
        sub={
          loading ? (
            ''
          ) : most ? (
            slower.length > 1 ? (
              <SomeNames cards={slower} />
            ) : (
              `${shortName(nameOf(most.repo))} ${most.history?.main.workflow ?? ''} ${signedPct(changeOf(most.history)?.pct ?? 0)}`
            )
          ) : (
            'No main workflow got slower'
          )
        }
      />
      <Stat
        id="repos-failure-rate"
        title="Failure rate"
        info={`${RATE_COUNTS} Runs of every branch count.`}
        {...(loading ? {} : { value: pct(rates.failedPct, 1) })}
        {...(failed > 0 ? { drill: { to: '/failures', label: 'See why they fail' } } : {})}
        sub={loading ? '' : failedOf(rates)}
      />
    </StatGrid>
  )
}

const useRepoFilter = (): [RepoFilter, (next: Partial<RepoFilter>) => void] => {
  const [query, change] = usePlaceQuery()
  const read = useMemo(() => readRepoFilter(query), [query])
  const caughtUp = useCaughtUp()
  const [search, setSearch] = useState(read.search)
  if (caughtUp && read.search !== search) setSearch(read.search)
  const filter = useMemo(() => ({ ...read, search }), [read, search])
  return [
    filter,
    (next) => {
      if (next.search !== undefined) setSearch(next.search)
      change((q) => writeRepoFilter(q, { ...next, search: next.search ?? search }))
    },
  ]
}

/** The state of every followed repository: which are broken and why, which are getting slower, and what each one ran. */
export const ReposPage = () => {
  const { data, isLoading, isError, error, refetch } = useOverview()
  const vars = useVariables()
  const room = useRoomForLists(ROOM_ROWS)
  const loading = useFirstLoad(isLoading, data !== undefined)
  const now = useNow(null)
  const [filter, onFilter] = useRepoFilter()
  const cards = useMemo(() => (data?.repos ?? []).filter((r) => matchesRepo(r.repo, vars)), [data, vars])
  const listed = useMemo(() => listedRepos(cards, filter), [cards, filter])
  return (
    <Page
      title="Repositories"
      subtitle="What is broken and why, what is getting slower and how every repository is doing."
      width="wide"
      actions={
        <Button
          variant="ghost"
          icon="download"
          disabled={loading || listed.length === 0}
          aria-label={`Save the repositories ${isRepoFiltered(filter) ? 'shown ' : ''}as CSV`}
          onClick={() =>
            saveCsv(`mitoshi-repositories-${new Date(now).toISOString().slice(0, 10)}.csv`, reposCsv(listed))
          }
        >
          CSV
        </Button>
      }
    >
      {isError && data === undefined ? (
        <div className="page-body fill-grid">
          <Cell id="repos-table" size="fill" title="Followed repositories">
            <ErrorState error={error} onRetry={() => void refetch()} />
          </Cell>
        </div>
      ) : (
        <div className="page-body fill-host">
          <Figures cards={cards} loading={loading} />
          <div className={`panel-frame repos-frame${room ? '' : ' is-whole'}`}>
            <RepoList
              followed={data?.repos.length ?? 0}
              cards={cards}
              listed={listed}
              window={data?.window}
              filter={filter}
              loading={loading}
              room={room}
              onFilter={onFilter}
            />
          </div>
        </div>
      )}
    </Page>
  )
}
