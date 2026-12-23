import { useCallback, useEffect, useMemo, useRef, useState, type KeyboardEvent, type ReactNode } from 'react'
import { replaceSearch, useSearch } from '../../app/urlState'
import { useVariables } from '../../app/variables'
import { plural } from '../../lib/format'
import { useMedia } from '../../lib/media'
import { isNotFound } from '../../lib/problem'
import { Button, Cell, Drawer, DrawerHead, ErrorState, Skeleton, useFirstLoad } from '../../ui'
import { OPEN, shortKey } from '../fleet/pick'
import { BESIDE } from '../fleet/room'
import { usePlaceQuery } from '../fleet/usePlaceQuery'
import { useLogs } from './api'
import { facetFields, formatCount, stampOf } from './derive'
import { Facets } from './Facets'
import { LineBody, RepeatBody } from './LineBody'
import { LinesPanel, type LogsView } from './LinesPanel'
import { NoLines } from './NoLines'
import { QueryBar } from './QueryBar'
import { toggleTerm } from './query'
import { repeatsOf, type Repeat } from './repeats'
import { QUERY_PARAM, queryIn, scopedQuery } from './scope'
import type { LogCoverage, LogLine } from './types'
import { useLogResults } from './useLogResults'
import '../fleet/pick.css'
import './logs.css'

const setQuery = (q: string, fallback: string): void =>
  replaceSearch((p) => {
    if (q === fallback) p.delete(QUERY_PARAM)
    else p.set(QUERY_PARAM, q)
  })

const missingEndpoint = {
  status: 404,
  data: {
    code: 'not_found',
    title: 'Log search is not available on this server',
    detail: 'Log search needs a server version that serves /api/logs.',
  },
}

const aboutFields =
  'The most frequent values of each field among the matching lines. Tick one to add it to the query, tick it again to take it out.'

/** How much a search covered, in one sentence. */
export const coverageLine = (c: LogCoverage): string => {
  const runs = `${c.truncated ? 'the newest ' : ''}${plural(c.runs_scanned, 'run')}`
  const missing =
    c.jobs_not_cached > 0
      ? `; ${c.jobs_not_cached} more ${c.jobs_not_cached === 1 ? 'is' : 'are'} not here`
      : ''
  return `Searched ${plural(c.jobs_searched, 'job log')} of ${runs}${missing}.`
}

type Opened = { line: LogLine } | { repeat: Repeat }

const OpenedPanel = ({ open, zone, onClose }: { open: Opened; zone: string; onClose: () => void }) => (
  <Cell
    size="fill"
    title={'line' in open ? 'Log line' : 'Repeated line'}
    meta={
      'line' in open
        ? stampOf(Date.parse(open.line.t), zone)
        : `${formatCount(open.repeat.lines.length)} times`
    }
    actions={<Button variant="ghost" icon="x" aria-label="Back to the fields" onClick={onClose} />}
  >
    <div className="pick-open">
      {'line' in open ? <LineBody line={open.line} /> : <RepeatBody r={open.repeat} />}
    </div>
  </Cell>
)

/** What the page keeps in its address: the view, and the row that is open beside the list. */
const useLogsPlace = () => {
  const [place, change] = usePlaceQuery()
  const onView = (next: LogsView): void =>
    change((q) => {
      q.delete(OPEN)
      if (next === 'repeated') q.set('view', next)
      else q.delete('view')
    })
  const onPick = useCallback(
    (id: string): void =>
      change((q) => {
        const key = shortKey(id)
        if (q.get(OPEN) === key) q.delete(OPEN)
        else q.set(OPEN, key)
      }),
    [change],
  )
  const onClose = (): void => change((q) => q.delete(OPEN))
  const view: LogsView = place.get('view') === 'repeated' ? 'repeated' : 'lines'
  return { view, asked: place.get(OPEN), onView, onPick, onClose }
}

/** `fallback` is the query of an address that has none, `reader` says and asks for the logs that are not here, and `reading` are the runs on their way, which the search waits for. */
export type LogSearchProps = { fallback?: string; fleet?: boolean; reader?: ReactNode; reading?: number }

/** The search over job logs: the query, the lines over time and one by one, and beside them the fields that narrow the search or the line that is open. A window without room for two opens a line in its row and the fields in a sheet. */
export const LogSearch = ({ fallback = '', fleet = false, reader = null, reading = 0 }: LogSearchProps) => {
  const query = queryIn(useSearch(), fallback)
  const answer = useLogs(scopedQuery(query, useVariables()), reading)
  const { data, isLoading, error, searching, failed, refetch } = answer
  const loading = useFirstLoad(isLoading, data !== undefined)
  const found = useLogResults(query, answer)
  const { view, asked, onView, onPick, onClose } = useLogsPlace()
  const repeats = useMemo(() => (view === 'repeated' ? repeatsOf(found.lines) : []), [view, found.lines])
  const beside = useMedia(BESIDE)
  const root = useRef<HTMLDivElement>(null)
  const [sheet, setSheet] = useState(false)
  const waited = useRef(false)

  useEffect(
    function readTheNewLogs() {
      if (reading === 0 && waited.current) void refetch()
      waited.current = reading > 0
    },
    [reading, refetch],
  )

  const entry = useMemo(
    () => (asked && view === 'lines' ? found.entries.find((e) => shortKey(e.id) === asked) : undefined),
    [asked, view, found.entries],
  )
  const repeat = useMemo(
    () => (asked && view === 'repeated' ? repeats.find((r) => shortKey(r.key) === asked) : undefined),
    [asked, view, repeats],
  )
  const open: Opened | null = entry ? { line: entry.line } : repeat ? { repeat } : null
  const onQuery = (q: string): void => setQuery(q, fallback)
  const fields = (
    <Facets
      fields={fleet ? facetFields : facetFields.filter((f) => f !== 'repo')}
      facets={found.facets}
      query={query}
      onToggle={(field, value) => onQuery(toggleTerm(query, field, value))}
    />
  )
  const close = (): void => {
    root.current?.querySelector<HTMLElement>('.lg-row.is-open > .lg-head')?.focus({ preventScroll: true })
    onClose()
  }
  const closeByKey = (e: KeyboardEvent<HTMLElement>): void => {
    if (e.key === 'Escape' && open && beside) close()
  }
  const covered = data?.coverage
  const missing = covered && (covered.jobs_not_cached > 0 || covered.truncated) ? coverageLine(covered) : null

  return (
    <div className="logs-root fill-host" ref={root} onKeyDown={closeByKey}>
      <QueryBar query={query} onSubmit={onQuery}>
        {beside ? null : (
          <Button icon="filter" onClick={() => setSheet(true)}>
            Fields
          </Button>
        )}
      </QueryBar>
      <div className="panel-frame logs-frame">
        {failed ? (
          <Cell title="Lines" id="logs-lines" size="fill">
            <ErrorState error={isNotFound(error) ? missingEndpoint : error} onRetry={() => void refetch()} />
          </Cell>
        ) : (
          <>
            <LinesPanel
              query={query}
              found={found}
              repeats={repeats}
              view={view}
              onView={onView}
              fleet={fleet}
              loading={loading}
              searching={searching}
              stale={error !== undefined}
              open={entry?.id ?? repeat?.key}
              onPick={beside ? onPick : undefined}
              covered={missing}
              top={reader}
            >
              <NoLines query={query} fallback={fallback} coverage={data?.coverage} onQuery={onQuery} />
            </LinesPanel>
            {!beside ? null : open ? (
              <OpenedPanel key={asked} open={open} zone={found.zone} onClose={close} />
            ) : (
              <Cell id="logs-fields" size="fill" title="Fields" info={aboutFields}>
                {loading ? <Skeleton lines={8} /> : fields}
              </Cell>
            )}
          </>
        )}
      </div>
      {beside ? null : (
        <Drawer open={sheet} onClose={() => setSheet(false)} label="Fields" side="end" className="logs-sheet">
          <div className="drawer-frame">
            <DrawerHead title="Fields" sub={aboutFields} onClose={() => setSheet(false)} />
            <div className="drawer-body">{fields}</div>
          </div>
        </Drawer>
      )}
    </div>
  )
}
