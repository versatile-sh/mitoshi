import { href, parseRoute, replaceHash, useHash } from '../../app/route'
import { Cell, Empty, ErrorState, Segmented, Skeleton, useFirstLoad } from '../../ui'
import { usePrsQuery } from './api'
import { selectPrs, viewCounts, type PrView } from './derive'
import { PrsTable } from './PrsTable'
import './prs.css'

const viewTitle: Record<PrView, string> = {
  open: 'Open',
  closed: 'Closed and merged',
  all: 'All pull requests',
}

/** Pull requests of the open repository with the state of their checks. */
export const PrsTab = ({ repo }: { repo: string }) => {
  const route = parseRoute(useHash(), repo)
  const view: PrView = route.name === 'repo' && route.tab === 'prs' ? (route.state ?? 'open') : 'open'
  const setView = (next: PrView): void =>
    replaceHash(href({ name: 'repo', repo, tab: 'prs', ...(next === 'open' ? {} : { state: next }) }))
  const { data, isLoading, isError, error, refetch } = usePrsQuery({ repo }, { skip: !repo })
  const first = useFirstLoad(isLoading, data !== undefined)
  const counts = viewCounts(data ?? [], repo)
  const prs = selectPrs(data ?? [], repo, view)

  return (
    <Cell
      id="prs"
      body="list"
      stale={isError && data !== undefined}
      title={viewTitle[view]}
      meta={data ? `${prs.length} shown` : undefined}
      scroll
      actions={
        <Segmented
          label="State"
          value={view}
          options={[
            { value: 'open', label: `Open ${counts.open}` },
            { value: 'closed', label: `Closed ${counts.closed}` },
            { value: 'all', label: `All ${counts.all}` },
          ]}
          onChange={setView}
        />
      }
    >
      {first ? (
        <Skeleton lines={8} />
      ) : isError && data === undefined ? (
        <ErrorState error={error} onRetry={() => void refetch()} />
      ) : prs.length === 0 ? (
        <Empty title={view === 'open' ? 'No open pull requests' : 'No pull requests here'}>
          {counts.all > 0
            ? 'Switch the state above to see the others.'
            : 'Pull requests of this repository appear here with the state of their checks.'}
        </Empty>
      ) : (
        <PrsTable prs={prs} />
      )}
    </Cell>
  )
}
