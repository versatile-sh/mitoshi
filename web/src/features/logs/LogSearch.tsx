import { useEffect, useMemo, useRef, useState, type ReactNode } from 'react'
import { plural } from '../../lib/format'
import { useConfig } from '../../app/config'
import { rangeSeconds, useTimeRange } from '../../app/range'
import { replaceSearch, useSearch } from '../../app/urlState'
import { useVariables } from '../../app/variables'
import { dayLabel } from '../../lib/chart/chartKit'
import { useRoomForLists } from '../../lib/media'
import { useNow } from '../../lib/now'
import { isNotFound } from '../../lib/problem'
import { usePrefs } from '../../lib/prefs'
import { Button, Cell, Empty, ErrorState, Segmented, Skeleton, useFirstLoad } from '../../ui'
import { docsAction, GuidedEmpty } from '../onboarding/empty'
import { useLogs, useLogsAsking } from './api'
import {
  bucketsFromHistogram,
  bucketsOver,
  extent,
  FACET_LIMIT,
  facetFields,
  facetValues,
  filterLines,
  formatCount,
  lineKey,
  linesLabel,
  narrowByVariables,
  rebin,
  shownLabel,
} from './derive'
import { ExportMenu } from './ExportMenu'
import { Facets } from './Facets'
import { Histogram } from './Histogram'
import { LogRow } from './LogRow'
import { QueryBar } from './QueryBar'
import { toggleTerm, type Field } from './query'
import { RepeatRow } from './RepeatRow'
import { repeatsOf } from './repeats'
import { countsOthers, scopedQuery } from './scope'
import type { LogCoverage } from './types'
import './logs.css'

const PAGE = 200
const EXAMPLES = ['level:error', 'job:test-shard -level:info']
const PARAM = 'q'

const setQuery = (q: string, fallback: string): void =>
  replaceSearch((p) => {
    if (q === fallback) p.delete(PARAM)
    else p.set(PARAM, q)
  })

const missingEndpoint = {
  status: 404,
  data: {
    code: 'not_found',
    title: 'Log search is not available on this server',
    detail: 'Log search needs a server version that serves /api/logs.',
  },
}

/** What the panel of lines shows: each line, or the ones that say the same thing as one row. */
export type LogsView = 'lines' | 'repeated'

export type LogSearchProps = {
  view: LogsView
  onView: (view: LogsView) => void
  fallback?: string
  fleet?: boolean
  reader?: ReactNode
  reading?: number
}

type NoLinesProps = {
  query: string
  fallback: string
  coverage: LogCoverage | null | undefined
  onQuery: (q: string) => void
}

const NoLines = ({ query, fallback, coverage, onQuery }: NoLinesProps) => {
  if (coverage && coverage.jobs_searched === 0)
    return (
      <GuidedEmpty
        title="No log to search yet"
        why={
          coverage.runs_scanned === 0
            ? 'No run finished in the time range, so there is no log.'
            : 'Mitoshi keeps the log of a failed job once somebody opens its run or asks to read it, and a team server can store every log. The search itself never downloads one.'
        }
        action={docsAction('CONFIG.md', 'Read how a server stores logs')}
      />
    )
  if (query && query === fallback)
    return (
      <GuidedEmpty
        title="No error line"
        why="The logs searched have none in the time range."
        action={{ kind: 'button', label: 'Show every line', onClick: () => onQuery('') }}
      />
    )
  return (
    <Empty title="No lines match this query">
      <p>
        Combine free text with <span className="mono">repo: workflow: job: step: level: run:</span> filters.
        Quote values with spaces and prefix a filter with <span className="mono">-</span> to exclude it.
      </p>
      <ul className="logs-examples">
        {EXAMPLES.map((ex) => (
          <li key={ex}>
            <button type="button" className="logs-example mono" onClick={() => onQuery(ex)}>
              {ex}
            </button>
          </li>
        ))}
      </ul>
    </Empty>
  )
}

/** How much a search covered, in one sentence. */
export const coverageLine = (c: LogCoverage): string => {
  const runs = `${c.truncated ? 'the newest ' : ''}${plural(c.runs_scanned, 'run')}`
  const missing =
    c.jobs_not_cached > 0
      ? `; ${c.jobs_not_cached} more ${c.jobs_not_cached === 1 ? 'is' : 'are'} not here`
      : ''
  return `Searched ${plural(c.jobs_searched, 'job log')} of ${runs}${missing}.`
}

const LinesMeta = ({ count, query }: { count: number; query: string }) =>
  `${linesLabel(count)}${useLogsAsking(query) ? ' · updating' : ''}`

type ResultsProps = Required<Pick<LogSearchProps, 'view' | 'onView' | 'fallback' | 'fleet'>> & {
  query: string
  asked: string
  answer: ReturnType<typeof useLogs>
  onQuery: (q: string) => void
}

const LogsResults = ({ query, asked, fallback, view, onView, fleet, answer, onQuery }: ResultsProps) => {
  const vars = useVariables()
  const time = useTimeRange()
  const { mode } = useConfig()
  const { data, isLoading, error, refetch, readAt } = answer
  const { timezone: zone } = usePrefs()
  const mounted = useNow(null)
  const stamp = readAt ?? mounted
  const first = useFirstLoad(isLoading, data !== undefined)
  const [shown, setShown] = useState(PAGE)
  const [open, setOpen] = useState<ReadonlySet<string>>(new Set())
  const lines = useMemo(() => {
    const found = narrowByVariables(data?.lines ?? [], vars)
    return (mode === 'demo' ? filterLines(found, query) : found).toSorted(
      (a, b) => Date.parse(b.t) - Date.parse(a.t),
    )
  }, [data, vars, query, mode])
  const exact =
    mode !== 'demo' && data !== undefined && data.histogram.length > 0 && !countsOthers(data.fields, vars)
  const total = exact && data ? data.total : lines.length
  const facets = useMemo(
    () =>
      exact && data
        ? data.fields
        : Object.fromEntries(facetFields.map((f) => [f, facetValues(lines, f, FACET_LIMIT)])),
    [exact, data, lines],
  )
  const rangeFrom = time.kind === 'custom' ? Date.parse(time.from) : stamp - rangeSeconds[time.preset] * 1000
  const rangeTo = time.kind === 'custom' ? Date.parse(time.to) : stamp
  const buckets = useMemo(() => {
    if (exact && data) return rebin(bucketsFromHistogram(data.histogram), rangeFrom, rangeTo, zone)
    const span = mode === 'demo' && lines.length > 0 ? extent(lines) : { from: rangeFrom, to: rangeTo }
    return bucketsOver(lines, span.from, span.to, zone)
  }, [lines, mode, exact, data, rangeFrom, rangeTo, zone])
  const repeats = useMemo(() => (view === 'repeated' ? repeatsOf(lines) : []), [view, lines])
  const dated = useMemo(() => {
    const [newest, oldest] = [lines[0], lines.at(-1)]
    return (
      newest !== undefined &&
      oldest !== undefined &&
      dayLabel(Date.parse(newest.t), zone) !== dayLabel(Date.parse(oldest.t), zone)
    )
  }, [lines, zone])

  const toggleField = (field: Field, value: string) => onQuery(toggleTerm(query, field, value))
  const toggleRow = (key: string) =>
    setOpen((cur) => {
      const next = new Set(cur)
      if (!next.delete(key)) next.add(key)
      return next
    })
  const visible = lines.slice(0, shown)
  const errors = exact
    ? buckets.reduce((n, b) => n + b.errors, 0)
    : lines.filter((l) => l.level === 'error').length
  const coverage = data?.coverage
  const room = useRoomForLists()
  const grouped = view === 'repeated'
  const rows = grouped ? repeats.length : lines.length

  return (
    <>
      {error ? (
        <Cell title="Logs" id="logs-error" size="fill">
          <ErrorState error={isNotFound(error) ? missingEndpoint : error} onRetry={() => void refetch()} />
        </Cell>
      ) : (
        <>
          <div className={`panel-frame logs-body${room ? '' : ' is-whole'}`}>
            <Cell
              id="logs-fields"
              size={room ? 'fill' : 'grow'}
              title="Fields"
              info="The most frequent values of each field among the matching lines. Click a value to add it to the query, click it again to remove it."
              data={lines.slice(0, PAGE)}
            >
              {first ? (
                <div className="logs-pad">
                  <Skeleton lines={6} />
                </div>
              ) : (
                <div className="logs-pane">
                  <div className="logs-scroll" tabIndex={0} role="region" aria-label="Fields, scrollable">
                    <Facets facets={facets} query={query} onToggle={toggleField} />
                  </div>
                </div>
              )}
            </Cell>
            <div className="logs-main">
              <Cell
                id="logs-histogram"
                body="chart"
                title="Matching lines over time"
                info="Lines that match the query, grouped in equal time buckets. The red part of a bar is the share of error lines."
                meta={`${formatCount(total)} lines · ${formatCount(errors)} errors`}
                data={buckets.map((b) => ({
                  from: new Date(b.start).toISOString(),
                  lines: b.total,
                  errors: b.errors,
                }))}
              >
                <div className="logs-chart">
                  {first ? <Skeleton lines={3} /> : <Histogram buckets={buckets} />}
                </div>
              </Cell>
              <Cell
                id="logs-lines"
                size={room ? 'fill' : 'grow'}
                title="Lines"
                info="Newest first. Select a line to see its full text and the run it came from. Repeated joins the loaded lines that say the same thing, whatever their numbers, times and ids."
                meta={first ? undefined : <LinesMeta count={lines.length} query={asked} />}
                metaReserve="000 lines"
                actions={
                  first || lines.length === 0 ? undefined : (
                    <>
                      <Segmented
                        label="Show"
                        value={view}
                        options={[
                          { value: 'lines', label: 'Newest' },
                          { value: 'repeated', label: 'Repeated' },
                        ]}
                        onChange={onView}
                      />
                      <ExportMenu lines={lines} visible={visible} total={total} query={query} />
                    </>
                  )
                }
                data={visible}
              >
                {first ? (
                  <div className="logs-pad">
                    <Skeleton lines={8} />
                  </div>
                ) : lines.length === 0 ? (
                  <div className="logs-pad">
                    <NoLines query={query} fallback={fallback} coverage={coverage} onQuery={onQuery} />
                  </div>
                ) : (
                  <div className="logs-pane">
                    <div
                      className="logs-scroll is-flush"
                      tabIndex={room ? 0 : undefined}
                      role="region"
                      aria-label={room ? 'Log lines, scrollable' : 'Log lines'}
                    >
                      <ul className="lg-list">
                        {grouped
                          ? repeats.slice(0, shown).map((r) => <RepeatRow key={r.key} r={r} />)
                          : visible.map((l, i) => {
                              const key = lineKey(l)
                              return (
                                <LogRow
                                  key={`${i}-${key}`}
                                  line={l}
                                  open={open.has(key)}
                                  onToggle={() => toggleRow(key)}
                                  fleet={fleet}
                                  dated={dated}
                                />
                              )
                            })}
                      </ul>
                    </div>
                    <div className="lg-foot">
                      <span className="lg-count mono">
                        {grouped
                          ? `${formatCount(rows)} different, in ${linesLabel(lines.length)}`
                          : shownLabel(visible.length, lines.length, total)}
                      </span>
                      {rows > shown ? (
                        <Button onClick={() => setShown((n) => n + PAGE)}>
                          {`Show ${formatCount(Math.min(PAGE, rows - shown))} more`}
                        </Button>
                      ) : null}
                    </div>
                  </div>
                )}
              </Cell>
            </div>
          </div>
        </>
      )}
    </>
  )
}

/** The search over job logs: the query, how much it covers, the histogram, the fields and the lines. `fallback` is the query of an address that has none, and `reading` the runs on their way, which the search waits for. */
export const LogSearch = ({
  view,
  onView,
  fallback = '',
  fleet = false,
  reader = null,
  reading = 0,
}: LogSearchProps) => {
  const query = new URLSearchParams(useSearch()).get(PARAM) ?? fallback
  const onQuery = (q: string): void => setQuery(q, fallback)
  const asked = scopedQuery(query, useVariables())
  const answer = useLogs(asked, reading)
  const { data, refetch } = answer
  const waited = useRef(false)

  useEffect(() => {
    if (reading === 0 && waited.current) void refetch()
    waited.current = reading > 0
  }, [reading, refetch])

  return (
    <div className="logs-root fill-host">
      <QueryBar query={query} onSubmit={onQuery}>
        {fleet || data?.coverage ? (
          <div className="logs-coverage">
            {data?.coverage ? <p>{coverageLine(data.coverage)}</p> : null}
            {reader}
          </div>
        ) : null}
      </QueryBar>
      <LogsResults
        key={query}
        query={query}
        asked={asked}
        fallback={fallback}
        view={view}
        onView={onView}
        fleet={fleet}
        answer={answer}
        onQuery={onQuery}
      />
    </div>
  )
}
