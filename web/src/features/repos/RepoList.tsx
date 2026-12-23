import { useContext, useMemo } from 'react'
import { clearVariables } from '../../app/variables'
import { roomFor, useFirstRows } from '../../lib/firstRows'
import { count, plural, relative } from '../../lib/format'
import { RELATIVE_TICK_MS, useNow } from '../../lib/now'
import { Cell, MultiSelect, OrgScope, SearchField, Skeleton, Table, Th, Toolbar } from '../../ui'
import { GuidedEmpty, NoFollowedRepos } from '../onboarding/empty'
import type { RepoCardData } from '../overview/types'
import { repoColumns } from './columns'
import { healths, isRepoFiltered, noRepoFilter, reasonParts, type RepoFilter } from './fleetRepos'
import { slotLabel, type HistoryWindow } from './history'
import { MissingRepos } from './MissingRepos'
import { healthText } from './RepoHealth'
import { RepoRow } from './RepoRow'
import { toggleRepoSort, type RepoSortKey } from './sort'

const MOST_ROWS = 300

const SLOWER = 'slower'

const showable = [...healths, SLOWER]

const showNames = {
  ...Object.fromEntries(healths.map((h) => [h, healthText[h].label])),
  [SLOWER]: 'Getting slower',
}

const repoKey = (card: RepoCardData): string => card.repo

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

const Rows = ({ listed, window }: Pick<ListProps, 'listed' | 'window'>) => {
  const now = useNow(RELATIVE_TICK_MS)
  const { rows, waiting } = useFirstRows(listed, repoKey)
  const per = slotLabel(window)
  return (
    <tbody style={roomFor(waiting)}>
      {rows.map((card) => (
        <RepoRow
          key={card.repo}
          card={card}
          window={window}
          per={per}
          {...reasonParts(card, now)}
          started={card.last_run ? relative(card.last_run.created_at, now) : ''}
        />
      ))}
    </tbody>
  )
}

/** Every followed repository, the ones in trouble first, with the search, the filters and the order kept in the address. */
export const RepoList = (p: ListProps) => {
  const { cards, listed, window, filter, loading, room, onFilter } = p
  const org = useContext(OrgScope)
  const shown = useMemo(() => listed.slice(0, MOST_ROWS), [listed])
  const columns = useMemo(() => repoColumns(cards, org), [cards, org])
  const head = (key: RepoSortKey) => ({
    sorted: filter.sort.key === key ? filter.sort.dir : null,
    onSort: () => onFilter({ sort: toggleRepoSort(filter.sort, key) }),
  })
  return (
    <Cell
      id="repos-table"
      size={room ? 'fill' : 'grow'}
      title="Followed repositories"
      info="Health is about the default branch. Failing: the newest finished run of a workflow failed. Needs attention: something failed in the last 24 hours, or under 80% of the runs of 7 days passed. Runs, Success and the bars count the runs of every branch. Duration is how long the workflow that takes most of the run time usually takes, and how its newer runs compare with the older ones."
      meta={
        loading || !isRepoFiltered(filter) ? undefined : `${count(listed.length)} of ${count(cards.length)}`
      }
      metaReserve={`${count(cards.length)} of ${count(cards.length)}`}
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
            options={showable}
            labels={showNames}
            value={filter.slower ? [...filter.health, SLOWER] : filter.health}
            onChange={(picked) =>
              onFilter({
                health: healths.filter((h) => picked.includes(h)),
                slower: picked.includes(SLOWER),
              })
            }
          />
        </Toolbar>
      }
    >
      <MissingRepos />
      {loading ? (
        <Skeleton lines={8} />
      ) : listed.length === 0 ? (
        <Empty {...p} />
      ) : (
        <>
          <Table className="rl-table" label="Followed repositories" sticky stack style={columns}>
            <thead>
              <tr>
                <Th className="col-main" {...head('repo')}>
                  Repository
                </Th>
                <Th className="rl-col-health" {...head('health')}>
                  Health
                </Th>
                <Th
                  num
                  tip="Runs of every branch that passed or failed. Under it: how many the range has, with those that were cancelled or skipped, have not finished, or are older and were not read."
                  {...head('runs')}
                >
                  Runs
                </Th>
                <Th
                  className="rl-col-bars"
                  tip="When these runs started, the failed ones in red at the foot. Each row is scaled to its own busiest slot; days start at midnight UTC."
                >
                  {slotLabel(window)}
                </Th>
                <Th
                  num
                  tip="How many of these runs passed. Under 5 runs it is a count, not a share."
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
            <Rows listed={shown} window={window} />
          </Table>
          {listed.length > MOST_ROWS ? (
            <p className="rl-end">
              {`The first ${MOST_ROWS} of ${count(listed.length)} are shown. Search or filter to reach the rest, or save them all as CSV.`}
            </p>
          ) : null}
        </>
      )}
    </Cell>
  )
}
