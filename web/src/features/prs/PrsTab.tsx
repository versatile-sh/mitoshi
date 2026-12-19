import { href, parseRoute, replaceHash, useHash } from '../../app/route'
import { Cell, ErrorState, Segmented, Skeleton, useFirstLoad } from '../../ui'
import { usePrsQuery } from './api'
import { selectPrs, viewCounts, type PrView } from './derive'
import { PrsTable } from './PrsTable'
import './prs.css'
import { GuidedEmpty } from '../onboarding/empty'

const viewTitle: Record<PrView, string> = {
  open: 'Open',
  closed: 'Closed and merged',
  all: 'All pull requests',
}

/** Pull requests of the open repository with the state of their checks. */
export const PrsTab = ({ repo }: { repo: string }) => {
  const route = parseRoute(useHash())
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
      size="flow"
      reason="The list is the content of its page, which scrolls."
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
        <GuidedEmpty
          title={view === 'open' ? 'No open pull requests' : 'No pull requests here'}
          why={
            counts.all > 0
              ? 'No pull request is in this state.'
              : 'Pull requests of this repository appear here with the state of their checks.'
          }
          action={{
            kind: 'link',
            href: `https://github.com/${repo}/pulls`,
            label: 'Open pull requests on GitHub',
            external: true,
          }}
        />
      ) : (
        <PrsTable prs={prs} />
      )}
    </Cell>
  )
}
