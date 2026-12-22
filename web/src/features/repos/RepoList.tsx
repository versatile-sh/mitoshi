import { useState } from 'react'
import { clearVariables } from '../../app/variables'
import { plural } from '../../lib/format'
import { RELATIVE_TICK_MS, useNow } from '../../lib/now'
import { Button, Cell, Chip, MultiSelect, SearchField, Skeleton, Table, Th, Toolbar } from '../../ui'
import { GuidedEmpty, NoFollowedRepos } from '../onboarding/empty'
import type { RepoCardData } from '../overview/types'
import { healths, isRepoFiltered, noRepoFilter, type RepoFilter } from './fleetRepos'
import { slotLabel, type HistoryWindow } from './history'
import { healthText } from './RepoHealth'
import { RepoRow } from './RepoRow'
import { toggleRepoSort, type RepoSortKey } from './sort'

const PAGE = 100
const WHOLE = 20
const MOST_ROWS = 300

const healthNames = Object.fromEntries(healths.map((h) => [h, healthText[h].label]))

type ListProps = {
  followed: number
  cards: RepoCardData[]
  listed: RepoCardData[]
  window: HistoryWindow | undefined
  filter: RepoFilter
  loading: boolean
  room: boolean
  onFilter: (next: Partial<RepoFilter>) => void
}

const Empty = ({ followed, cards, onFilter }: ListProps) => {
  if (followed === 0) return <NoFollowedRepos />
  if (cards.length === 0)
    return (
      <GuidedEmpty
        title="No repository matches the Repository filter"
        why="The filter at the top of the page leaves out every followed repository."
        action={{ kind: 'button', label: 'Clear the filter', onClick: clearVariables }}
      />
    )
  return (
    <GuidedEmpty
      title="No repository matches"
      why={`None of the ${plural(cards.length, 'repository', 'repositories')} fits this search and these filters.`}
      action={{ kind: 'button', label: 'Clear the filters', onClick: () => onFilter(noRepoFilter) }}
    />
  )
}

/** Every followed repository, the ones in trouble first, with the search, the filters and the order kept in the address. */
export const RepoList = (p: ListProps) => {
  const { cards, listed, window, filter, loading, room, onFilter } = p
  const now = useNow(RELATIVE_TICK_MS)
  const view = JSON.stringify([filter.health, filter.slower, filter.search])
  const [more, setMore] = useState({ view, pages: 0 })
  const pages = more.view === view ? more.pages : 0
  const limit = Math.min(MOST_ROWS, (room ? PAGE : WHOLE) + pages * PAGE)
  const hidden = Math.max(0, listed.length - limit)
  const per = slotLabel(window)
  const head = (key: RepoSortKey) => ({
    sorted: filter.sort.key === key ? filter.sort.dir : null,
    onSort: () => onFilter({ sort: toggleRepoSort(filter.sort, key) }),
  })
  return (
    <Cell
      id="repos-table"
      size={room ? 'fill' : 'grow'}
      title="Followed repositories"
      info="Failing: the newest finished run of a workflow on the default branch failed. Attention: something failed in the last 24 hours, or under 80% of the runs of 7 days passed. Duration is the median of the workflow that takes most of the run time, and how its newer runs compare with the older ones."
      meta={loading || !isRepoFiltered(filter) ? undefined : `${listed.length} of ${cards.length}`}
      actions={
        <Toolbar>
          <SearchField
            label="Search repositories"
            placeholder="Search"
            value={filter.search}
            onChange={(search) => onFilter({ search })}
          />
          <MultiSelect
            label="Health"
            options={[...healths]}
            labels={healthNames}
            value={filter.health}
            onChange={(picked) => onFilter({ health: healths.filter((h) => picked.includes(h)) })}
          />
        </Toolbar>
      }
    >
      {loading ? (
        <Skeleton lines={8} />
      ) : listed.length === 0 ? (
        <Empty {...p} />
      ) : (
        <>
          {filter.slower ? (
            <p className="rl-picks">
              <Chip removeLabel="Show every repository" onRemove={() => onFilter({ slower: false })}>
                Getting slower
              </Chip>
            </p>
          ) : null}
          <Table className="rl-table" label="Followed repositories" sticky stack>
            <thead>
              <tr>
                <Th className="col-main" {...head('repo')}>
                  Repository
                </Th>
                <Th className="rl-col-health" {...head('health')}>
                  Health
                </Th>
                <Th num {...head('runs')}>
                  Runs
                </Th>
                <Th
                  className="rl-col-bars"
                  tip="Finished runs, the failed ones in red at the foot. Each row is scaled to its own busiest slot; days start at midnight UTC."
                >
                  {per}
                </Th>
                <Th
                  num
                  tip="The share of the finished runs of the default branch that passed in the last 7 days."
                  {...head('success')}
                >
                  Success
                </Th>
                <Th num {...head('duration')}>
                  Duration
                </Th>
                <Th className="rl-opt-trend" {...head('trend')}>
                  Trend
                </Th>
                <Th className="rl-col-last" {...head('last')}>
                  Last run
                </Th>
              </tr>
            </thead>
            <tbody>
              {listed.slice(0, limit).map((card) => (
                <RepoRow key={card.repo} card={card} window={window} per={per} now={now} />
              ))}
            </tbody>
          </Table>
          {hidden > 0 ? (
            <p className="ins-more rl-more">
              {limit < MOST_ROWS ? (
                <Button onClick={() => setMore({ view, pages: pages + 1 })}>
                  {`Show ${Math.min(PAGE, hidden, MOST_ROWS - limit)} more`}
                </Button>
              ) : null}
              <span className="muted">
                {limit < MOST_ROWS
                  ? `${limit} of ${listed.length} shown`
                  : `The first ${MOST_ROWS} of ${listed.length} are shown. Search or filter to reach the rest, or save them all as CSV.`}
              </span>
            </p>
          ) : null}
        </>
      )}
    </Cell>
  )
}
