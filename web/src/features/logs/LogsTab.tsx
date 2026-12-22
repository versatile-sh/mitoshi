import { useMemo, useState } from 'react'
import { plural } from '../../lib/format'
import { useConfig } from '../../app/config'
import { rangeSeconds, useTimeRange } from '../../app/range'
import { replaceSearch, useSearch } from '../../app/urlState'
import { useVariables } from '../../app/variables'
import { useRoomForLists } from '../../lib/media'
import { useNow } from '../../lib/now'
import { isNotFound } from '../../lib/problem'
import { usePrefs } from '../../lib/prefs'
import { Button, Cell, Empty, ErrorState, Skeleton, useFirstLoad } from '../../ui'
import { useLogs } from './api'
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
import './logs.css'

const PAGE = 200
const EXAMPLES = ['level:error', 'job:test-shard -level:info']
const PARAM = 'q'

const setQuery = (q: string): void =>
  replaceSearch((p) => {
    if (q) p.set(PARAM, q)
    else p.delete(PARAM)
  })

const missingEndpoint = {
  status: 404,
  data: {
    code: 'not_found',
    title: 'Log search is not available on this server',
    detail: 'Log search needs a server version that serves /api/logs.',
  },
}

const Examples = () => (
  <Empty title="No lines match this query">
    <p>
      Combine free text with <span className="mono">repo: workflow: job: step: level: run:</span> filters.
      Quote values with spaces and prefix a filter with <span className="mono">-</span> to exclude it.
    </p>
    <ul className="logs-examples">
      {EXAMPLES.map((ex) => (
        <li key={ex}>
          <button type="button" className="logs-example mono" onClick={() => setQuery(ex)}>
            {ex}
          </button>
        </li>
      ))}
    </ul>
  </Empty>
)

const LogsResults = ({ query }: { query: string }) => {
  const vars = useVariables()
  const time = useTimeRange()
  const { mode } = useConfig()
  const scope = vars.repo[0]
  const { data, isLoading, isFetching, error, refetch, fulfilledTimeStamp } = useLogs(
    scope ? `${query} repo:${scope}`.trim() : query,
  )
  const { timezone: zone } = usePrefs()
  const mounted = useNow(null)
  const stamp = fulfilledTimeStamp ?? mounted
  const first = useFirstLoad(isLoading, data !== undefined)
  const [shown, setShown] = useState(PAGE)
  const [open, setOpen] = useState<ReadonlySet<string>>(new Set())

  const narrowed = vars.repo.length > (scope ? 1 : 0) || vars.workflow.length > 0
  const lines = useMemo(() => {
    const found = narrowByVariables(data?.lines ?? [], vars)
    return (mode === 'demo' ? filterLines(found, query) : found).toSorted(
      (a, b) => Date.parse(b.t) - Date.parse(a.t),
    )
  }, [data, vars, query, mode])
  const exact = !narrowed && mode !== 'demo' && data !== undefined && data.histogram.length > 0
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

  const toggleField = (field: Field, value: string) => setQuery(toggleTerm(query, field, value))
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

  return (
    <>
      {error ? (
        <Cell title="Logs" id="logs-error" size="fill">
          <ErrorState error={isNotFound(error) ? missingEndpoint : error} onRetry={() => void refetch()} />
        </Cell>
      ) : (
        <>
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
            <Cell
              id="logs-lines"
              size={room ? 'fill' : 'grow'}
              title="Lines"
              info="Newest first. Select a line to see its full text and the run it came from."
              meta={first ? undefined : `${linesLabel(lines.length)}${isFetching ? ' · updating' : ''}`}
              metaReserve="000 lines"
              actions={
                first || lines.length === 0 ? undefined : (
                  <ExportMenu lines={lines} visible={visible} total={total} query={query} />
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
                  <Examples />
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
                      {visible.map((l, i) => {
                        const key = lineKey(l)
                        return (
                          <LogRow
                            key={`${i}-${key}`}
                            line={l}
                            open={open.has(key)}
                            onToggle={() => toggleRow(key)}
                          />
                        )
                      })}
                    </ul>
                  </div>
                  <div className="lg-foot">
                    <span className="lg-count mono">{shownLabel(visible.length, lines.length, total)}</span>
                    {lines.length > shown ? (
                      <Button onClick={() => setShown((n) => n + PAGE)}>
                        {`Show ${formatCount(Math.min(PAGE, lines.length - shown))} more`}
                      </Button>
                    ) : null}
                  </div>
                </div>
              )}
            </Cell>
          </div>
        </>
      )}
      {coverage ? (
        <p className="logs-coverage muted">
          {`Searched ${plural(coverage.jobs_searched, 'cached job log')} of ${plural(coverage.runs_scanned, 'run')}. ${plural(coverage.jobs_not_cached, 'job has', 'jobs have')} no cached log and ${coverage.jobs_not_cached === 1 ? 'is' : 'are'} not searched; open a run to cache its logs.${coverage.truncated ? ' The scan was cut at its limit.' : ''}`}
        </p>
      ) : null}
    </>
  )
}

/** Search of the cached job logs of the open repository by text, workflow, job, step and level. */
export const LogsTab = () => {
  const query = new URLSearchParams(useSearch()).get(PARAM) ?? ''
  return (
    <div className="logs-root fill-host">
      <QueryBar query={query} onSubmit={setQuery} />
      <LogsResults key={query} query={query} />
    </div>
  )
}
