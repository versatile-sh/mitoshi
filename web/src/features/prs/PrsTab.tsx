import { useMemo, useState } from 'react'
import { replacePlace } from '../../app/address'
import { href, parseRoute, usePlace } from '../../app/route'
import { Button, Cell, ErrorState, Segmented, SearchField, Skeleton, Toolbar, useFirstLoad } from '../../ui'
import { GuidedEmpty } from '../onboarding/empty'
import { pageOf, useLazyPrsPageQuery, usePrCountsQuery, usePrsPageQuery } from './api'
import { headMeta, joinPages, searchHint, searchPrs, segmentLabel, type PrView } from './derive'
import { PrsTable } from './PrsTable'
import type { PrCounts, PrPage, PrSummary } from './types'
import './prs.css'

const viewTitle: Record<PrView, string> = {
  open: 'Open',
  closed: 'Closed and merged',
  all: 'All pull requests',
}

type PrsPanelProps = {
  repo: string
  view: PrView
  onView: (view: PrView) => void
  prs: PrSummary[]
  counts: PrCounts | undefined
  hasMore: boolean
  loadingMore: boolean
  moreFailed: boolean
  onLoadMore: () => void
  search: string
  onSearch: (query: string) => void
  loading: boolean
  stale: boolean
  error: unknown
  onRetry: () => void
}

const emptyTitle = (searching: boolean, view: PrView): string => {
  if (searching) return 'No pull request matches'
  return view === 'open' ? 'No open pull requests' : 'No pull requests here'
}

const emptyWhy = (searching: boolean, counts: PrCounts | undefined): string => {
  if (searching) return 'No loaded pull request fits this search.'
  if ((counts?.all ?? 0) > 0) return 'No pull request is in this state.'
  return 'Pull requests of this repository appear here with the state of their checks.'
}

/** The head meta of the panel: the loaded rows against the real total, or the search hits among the loaded rows. */
export const panelMeta = (p: Pick<PrsPanelProps, 'prs' | 'search' | 'counts' | 'view' | 'hasMore'>): string =>
  p.search.trim() === ''
    ? headMeta(p.prs.length, p.counts?.[p.view], p.hasMore)
    : `${searchPrs(p.prs, p.search).length} of ${p.prs.length} loaded`

/** The search field and the state segments, whose labels carry the real totals. */
export const PrsControls = (p: PrsPanelProps) => (
  <Toolbar>
    <SearchField
      label="Search pull requests"
      placeholder={searchHint(p.prs.length, p.hasMore)}
      value={p.search}
      onChange={p.onSearch}
    />
    <Segmented
      label="State"
      value={p.view}
      options={[
        { value: 'open', label: segmentLabel('Open', p.counts, 'open') },
        { value: 'closed', label: segmentLabel('Closed', p.counts, 'closed') },
        { value: 'all', label: segmentLabel('All', p.counts, 'all') },
      ]}
      onChange={p.onView}
    />
  </Toolbar>
)

/** The rows loaded so far and the button that appends the next older page. */
export const PrsBody = (p: PrsPanelProps) => {
  const rows = useMemo(() => searchPrs(p.prs, p.search), [p.prs, p.search])
  const searching = p.search.trim() !== ''
  const failed = p.error !== null && p.error !== undefined
  if (p.loading) return <Skeleton lines={8} />
  if (failed && p.prs.length === 0) return <ErrorState error={p.error} onRetry={p.onRetry} />
  if (rows.length === 0 && !p.hasMore)
    return (
      <GuidedEmpty
        title={emptyTitle(searching, p.view)}
        why={emptyWhy(searching, p.counts)}
        action={
          searching
            ? { kind: 'button', label: 'Clear the search', onClick: () => p.onSearch('') }
            : {
                kind: 'link',
                href: `https://github.com/${p.repo}/pulls`,
                label: 'Open pull requests on GitHub',
                external: true,
              }
        }
      />
    )
  return (
    <>
      {rows.length > 0 ? <PrsTable prs={rows} /> : null}
      {p.hasMore ? (
        <div className="pr-more">
          <Button variant="secondary" onClick={p.onLoadMore} disabled={p.loadingMore}>
            {p.loadingMore ? 'Loading older pull requests' : 'Load older pull requests'}
          </Button>
          {p.moreFailed ? (
            <span role="alert">Older pull requests could not be loaded. Try again.</span>
          ) : null}
        </div>
      ) : null}
    </>
  )
}

const PrsPanel = (p: PrsPanelProps) => (
  <Cell
    id="prs"
    body="list"
    stale={p.stale}
    title={viewTitle[p.view]}
    meta={p.loading ? undefined : panelMeta(p)}
    size="fill"
    actions={<PrsControls {...p} />}
  >
    <PrsBody {...p} />
  </Cell>
)

type Tail = { next: string | undefined; hasMore: boolean }

type ListProps = { repo: string; view: PrView; onView: (view: PrView) => void }

const PrsList = ({ repo, view, onView }: ListProps) => {
  const newest = usePrsPageQuery(pageOf(repo, view), { skip: !repo })
  const counts = usePrCountsQuery({ repo }, { skip: !repo })
  const [loadOlder] = useLazyPrsPageQuery()
  const [older, setOlder] = useState<PrSummary[]>([])
  const [tail, setTail] = useState<Tail | null>(null)
  const [loadingMore, setLoadingMore] = useState(false)
  const [moreFailed, setMoreFailed] = useState(false)
  const [search, setSearch] = useState('')
  const first = useFirstLoad(newest.isLoading, newest.data !== undefined)
  const head: PrPage | undefined = newest.data
  const hasMore = tail ? tail.hasMore : (head?.has_more ?? false)
  const next = tail ? tail.next : head?.next
  const prs = useMemo(() => joinPages(head?.prs ?? [], older), [head, older])

  const more = async (): Promise<void> => {
    if (next === undefined) return
    setLoadingMore(true)
    setMoreFailed(false)
    try {
      const page = await loadOlder({ ...pageOf(repo, view), cursor: next }, true).unwrap()
      setOlder((o) => joinPages(o, page.prs))
      setTail({ next: page.next, hasMore: page.has_more })
    } catch {
      setMoreFailed(true)
    } finally {
      setLoadingMore(false)
    }
  }

  return (
    <PrsPanel
      repo={repo}
      view={view}
      onView={onView}
      prs={prs}
      counts={counts.data}
      hasMore={hasMore}
      loadingMore={loadingMore}
      moreFailed={moreFailed}
      onLoadMore={() => void more()}
      search={search}
      onSearch={setSearch}
      loading={first}
      stale={newest.isError && head !== undefined}
      error={newest.isError ? newest.error : null}
      onRetry={() => void newest.refetch()}
    />
  )
}

/** Pull requests of the open repository with the state of their checks; the state filter and the paging are server-side. */
export const PrsTab = ({ repo }: { repo: string }) => {
  const route = parseRoute(usePlace())
  const view: PrView = route.name === 'repo' && route.tab === 'prs' ? (route.state ?? 'open') : 'open'
  const setView = (next: PrView): void =>
    replacePlace(href({ name: 'repo', repo, tab: 'prs', ...(next === 'open' ? {} : { state: next }) }))
  return <PrsList key={`${repo}|${view}`} repo={repo} view={view} onView={setView} />
}
