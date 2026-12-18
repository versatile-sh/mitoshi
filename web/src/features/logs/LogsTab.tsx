import { useMemo, useState } from 'react'
import { useConfig } from '../../app/config'
import { rangeSeconds, useTimeRange } from '../../app/range'
import { replaceSearch, useSearch } from '../../app/urlState'
import { useVariables } from '../../app/variables'
import { Button, Cell, Empty, ErrorState, Skeleton, useFirstLoad } from '../../ui'
import { useLogs } from './api'
import {
  bucketize,
  bucketsFromHistogram,
  extent,
  facetFields,
  facetValues,
  filterLines,
  lineKey,
  narrowByVariables,
} from './derive'
import { Facets } from './Facets'
import { Histogram } from './Histogram'
import { LogRow } from './LogRow'
import { QueryBar } from './QueryBar'
import { toggleTerm, type Field } from './query'
import './logs.css'

const PAGE = 200
const BUCKETS = 48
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

const isNotFound = (e: unknown): boolean =>
  typeof e === 'object' && e !== null && 'status' in e && e.status === 404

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
  const { data, isLoading, isFetching, error, refetch } = useLogs(
    scope ? `${query} repo:${scope}`.trim() : query,
  )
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
      exact && data ? data.fields : Object.fromEntries(facetFields.map((f) => [f, facetValues(lines, f, 8)])),
    [exact, data, lines],
  )
  const buckets = useMemo(() => {
    if (exact && data) return bucketsFromHistogram(data.histogram)
    const now = Date.now()
    const span =
      mode === 'demo' || lines.length === 0
        ? extent(lines)
        : time.kind === 'custom'
          ? { from: Date.parse(time.from), to: Date.parse(time.to) }
          : { from: now - rangeSeconds[time.preset] * 1000, to: now }
    return bucketize(lines, span.from, span.to, BUCKETS)
  }, [lines, mode, time, exact, data])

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

  return (
    <>
      {coverage ? (
        <p className="logs-coverage muted">
          {`Searched ${coverage.jobs_searched} cached ${coverage.jobs_searched === 1 ? 'job log' : 'job logs'} of ${coverage.runs_scanned} ${coverage.runs_scanned === 1 ? 'run' : 'runs'}. ${coverage.jobs_not_cached} ${coverage.jobs_not_cached === 1 ? 'job has' : 'jobs have'} no cached log and ${coverage.jobs_not_cached === 1 ? 'is' : 'are'} not searched; open a run to cache its logs.${coverage.truncated ? ' The scan was cut at its limit.' : ''}`}
        </p>
      ) : null}
      {error ? (
        <Cell title="Logs" id="logs-error">
          <ErrorState error={isNotFound(error) ? missingEndpoint : error} onRetry={() => void refetch()} />
        </Cell>
      ) : (
        <>
          <Cell
            id="logs-histogram"
            body="chart"
            title="Matching lines over time"
            info="Lines that match the query, grouped in equal time buckets. The red part of a bar is the share of error lines."
            meta={`${total} lines · ${errors} errors`}
            data={buckets.map((b) => ({
              from: new Date(b.from).toISOString(),
              lines: b.total,
              errors: b.errors,
            }))}
          >
            {first ? <Skeleton lines={3} /> : <Histogram buckets={buckets} total={total} />}
          </Cell>
          <div className="logs-body">
            <Cell
              id="logs-fields"
              body="list"
              scroll
              title="Fields"
              info="The most frequent values of each field among the matching lines. Click a value to add it to the query, click it again to remove it."
              data={lines.slice(0, PAGE)}
            >
              {first ? (
                <Skeleton lines={6} />
              ) : (
                <Facets facets={facets} query={query} onToggle={toggleField} />
              )}
            </Cell>
            <Cell
              id="logs-lines"
              body="list"
              scroll
              title="Lines"
              info="Newest first. Select a line to see its full text and the run it came from."
              meta={
                first
                  ? undefined
                  : `${lines.length} lines${lines.length > shown ? ` · showing first ${shown}` : ''}${isFetching ? ' · updating' : ''}`
              }
              data={visible}
            >
              {first ? (
                <Skeleton lines={8} />
              ) : lines.length === 0 ? (
                <Examples />
              ) : (
                <>
                  <ul className="log-list">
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
                  {lines.length > shown ? (
                    <div className="log-more">
                      <Button onClick={() => setShown((n) => n + PAGE)}>Show more</Button>
                    </div>
                  ) : null}
                </>
              )}
            </Cell>
          </div>
        </>
      )}
    </>
  )
}

/** Search of the cached job logs of the open repository by text, workflow, job, step and level. */
export const LogsTab = () => {
  const query = new URLSearchParams(useSearch()).get(PARAM) ?? ''
  return (
    <div className="logs-root">
      <QueryBar query={query} onSubmit={setQuery} />
      <LogsResults key={query} query={query} />
    </div>
  )
}
