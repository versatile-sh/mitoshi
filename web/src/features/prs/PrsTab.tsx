import { useMemo, useState } from 'react'
import { parseRoute, usePlace } from '../../app/route'
import { plural } from '../../lib/format'
import { repoWeb } from '../../lib/githubWeb'
import { Button, Cell, ErrorState, Note, Segmented, SearchField, Skeleton, Toolbar } from '../../ui'
import { usePlaceQuery } from '../fleet/usePlaceQuery'
import { GuidedEmpty, type EmptyAction } from '../onboarding/empty'
import { usePrCountsQuery, type PagedState } from './api'
import { headMeta, prsIn, searchHint, searchPrs, segmentLabel, type PrView } from './derive'
import { listedPrs, noPrFilter, usePrFilter, type PrFilter } from './list'
import { PrsTable } from './PrsTable'
import type { PrCounts, PrSummary } from './types'
import { usePrPages } from './usePrPages'
import './prs.css'

const LIST = 'prs'

const viewTitle: Record<PrView, string> = {
  open: 'Open pull requests',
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
  filter: Pick<PrFilter, 'search' | 'sort'>
  onFilter: (next: Partial<PrFilter>) => void
  isComing: boolean
  failed: { state: PagedState; error: unknown } | null
  stale: boolean
  onRetry: () => void
}

const emptyTitle = (searching: boolean, view: PrView): string => {
  if (searching) return 'No pull request matches'
  return view === 'open' ? 'No open pull requests' : 'No pull requests here'
}

const emptyWhy = (searching: boolean, loaded: number, counts: PrCounts | undefined): string => {
  if (searching) return `None of the ${plural(loaded, 'loaded pull request')} fits this search.`
  if ((counts?.all ?? 0) > 0) return 'No pull request is in this state.'
  return 'Pull requests of this repository appear here with what each one waits for.'
}

type Loaded = Pick<PrsPanelProps, 'prs' | 'filter' | 'counts' | 'view' | 'hasMore' | 'isComing' | 'failed'>

/** The head meta of the panel: the loaded rows against the real total, or the search hits among the loaded rows. */
export const panelMeta = (p: Loaded): string => {
  const isPart = p.isComing || p.failed !== null
  if (isPart && p.prs.length === 0) return ''
  return p.filter.search.trim() === ''
    ? headMeta(p.view, p.prs.length, p.counts?.[p.view], p.hasMore || isPart)
    : `${searchPrs(p.prs, p.filter.search).length} of ${p.prs.length} loaded`
}

/** The search field and the state segments, whose labels carry the real totals. */
export const PrsControls = (p: PrsPanelProps) => (
  <Toolbar>
    <SearchField
      label="Search pull requests"
      placeholder={searchHint(p.prs.length, p.hasMore)}
      value={p.filter.search}
      onChange={(search) => p.onFilter({ search })}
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

const Older = ({ hasMore, loadingMore, moreFailed, onLoadMore }: PrsPanelProps) =>
  hasMore ? (
    <div className="pr-more">
      <Button variant="secondary" aria-disabled={loadingMore} onClick={loadingMore ? undefined : onLoadMore}>
        {loadingMore ? 'Loading older pull requests' : 'Load older pull requests'}
      </Button>
      {moreFailed ? <span role="alert">Older pull requests could not be loaded. Try again.</span> : null}
    </div>
  ) : null

const nextStep = (p: PrsPanelProps, searching: boolean): EmptyAction => {
  if (p.hasMore) return { kind: 'form', form: <Older {...p} /> }
  if (searching)
    return { kind: 'button', label: 'Clear the search', onClick: () => p.onFilter({ search: '' }) }
  return {
    kind: 'link',
    href: `${repoWeb({ repo: p.repo })}/pulls`,
    label: 'Pull requests on GitHub',
    external: true,
  }
}

const NoPrs = (p: PrsPanelProps) => {
  const searching = p.filter.search.trim() !== ''
  return (
    <GuidedEmpty
      title={emptyTitle(searching, p.view)}
      why={emptyWhy(searching, p.prs.length, p.counts)}
      action={nextStep(p, searching)}
    />
  )
}

/** The rows loaded so far, what is missing from them and the button that appends the next older page. */
export const PrsBody = (p: PrsPanelProps) => {
  const { search, sort } = p.filter
  const rows = useMemo(() => listedPrs(p.prs, { ...noPrFilter, search, sort }), [p.prs, search, sort])
  if (p.isComing && rows.length === 0) return <Skeleton lines={8} />
  if (p.failed && p.prs.length === 0) return <ErrorState error={p.failed.error} onRetry={p.onRetry} />
  return (
    <>
      {p.failed ? (
        <Note
          icon="alert"
          tone="danger"
          action={
            <Button variant="ghost" onClick={p.onRetry}>
              Retry
            </Button>
          }
        >
          The {p.failed.state} pull requests could not be loaded.
        </Note>
      ) : null}
      {rows.length > 0 ? (
        <>
          <PrsTable prs={rows} loaded={p.prs} sort={sort} onSort={(next) => p.onFilter({ sort: next })} />
          {p.isComing ? <Skeleton /> : null}
          <Older {...p} />
        </>
      ) : (
        <NoPrs {...p} />
      )}
    </>
  )
}

const PrsPanel = (p: PrsPanelProps) => (
  <Cell
    id={LIST}
    body="list"
    stale={p.stale}
    title={viewTitle[p.view]}
    meta={panelMeta(p) || undefined}
    size="fill"
    actions={<PrsControls {...p} />}
  >
    <PrsBody {...p} />
  </Cell>
)

type ListProps = { repo: string; view: PrView; onView: (view: PrView) => void }

const PrsList = ({ repo, view, onView }: ListProps) => {
  const open = usePrPages(repo, 'open', view !== 'closed')
  const closed = usePrPages(repo, 'closed', view !== 'open')
  const counts = usePrCountsQuery({ repo }, { skip: !repo })
  const [filter, onFilter] = usePrFilter()
  const [older, setOlder] = useState<{ view: PrView; is: 'loading' | 'failed' } | null>(null)
  const pages = [open, closed].filter((p) => p.wanted)
  const lost = pages.filter((p) => !p.isHere && p.isError)
  const prs = useMemo(() => prsIn(view, open.prs, closed.prs), [view, open.prs, closed.prs])

  const show = (next: PrView): void => {
    document.querySelector(`#${LIST} > .cell-body`)?.scrollTo({ top: 0 })
    onView(next)
  }
  const more = async (): Promise<void> => {
    setOlder({ view, is: 'loading' })
    try {
      await Promise.all(pages.map((p) => p.more()))
      setOlder(null)
    } catch {
      setOlder({ view, is: 'failed' })
    }
  }

  return (
    <PrsPanel
      repo={repo}
      view={view}
      onView={show}
      prs={prs}
      counts={counts.data}
      hasMore={pages.some((p) => p.hasMore)}
      loadingMore={older?.view === view && older.is === 'loading'}
      moreFailed={older?.view === view && older.is === 'failed'}
      onLoadMore={() => void more()}
      filter={filter}
      onFilter={onFilter}
      isComing={pages.some((p) => !p.isHere && !p.isError)}
      failed={lost[0] ?? null}
      stale={pages.some((p) => p.isHere && p.isError)}
      onRetry={() => {
        for (const p of lost) void p.refetch()
      }}
    />
  )
}

/** Pull requests of the open repository with the state of their checks; the state filter and the paging are server-side. */
export const PrsTab = ({ repo }: { repo: string }) => {
  const route = parseRoute(usePlace())
  const [, change] = usePlaceQuery()
  const view: PrView = route.name === 'repo' && route.tab === 'prs' ? (route.state ?? 'open') : 'open'
  const setView = (next: PrView): void =>
    change((q) => (next === 'open' ? q.delete('state') : q.set('state', next)))
  return <PrsList key={repo} repo={repo} view={view} onView={setView} />
}
