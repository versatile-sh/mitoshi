import { runHref } from '../../app/route'
import { relative, shortSha } from '../../lib/format'
import { RELATIVE_TICK_MS, useNow } from '../../lib/now'
import { runIdLabel } from '../../lib/runName'
import { Icon, RouteLink, Tooltip } from '../../ui'
import { ms, outcomeLabel } from './derive'
import './history.css'
import { outcomeIcon } from './parts'
import type { PastResult } from './types'

/** The most results the strip draws; the list has every one. */
export const STRIP_RESULTS = 60

const NEAR = 18

/** The run of a past result, with the test open in it. */
export const pastRun = (repo: string, r: StripResult, test: string): string =>
  runHref({ repo, id: r.run_id, attempt: r.run_attempt }, { tab: 'tests', tests: { test } })

/** The workflow and number of a run, or its id when it has no number. */
export const runName = (r: Pick<PastResult, 'workflow' | 'run_number' | 'run_id'>): string =>
  [r.workflow, r.run_number ? `#${r.run_number}` : runIdLabel(r.run_id)].filter(Boolean).join(' ')

/** Whether two results are of the same attempt of the same run. */
export const sameResult = (a: StripResult, b: StripResult | null): boolean =>
  b !== null && a.run_id === b.run_id && a.run_attempt === b.run_attempt

/** What the strip draws of a result. */
export type StripResult = Omit<PastResult, 'retries'>

type ColumnProps = { result: StripResult; to: string; flagged: boolean; height: number }

const Column = ({ result: r, to, flagged, height }: ColumnProps) => (
  <Tooltip
    title={`${outcomeLabel[r.outcome]}${flagged ? ', first of the present failures' : ''}`}
    description={[
      runName(r),
      `${r.branch} ${shortSha(r.sha)}`.trim(),
      r.duration_ms === null ? 'no duration' : ms(r.duration_ms),
    ]
      .filter(Boolean)
      .join(' · ')}
  >
    {(bind) => (
      <RouteLink
        to={to}
        tabIndex={-1}
        className={`e2e-strip-run is-${r.outcome}`}
        onPointerEnter={bind.onPointerEnter}
        onPointerLeave={bind.onPointerLeave}
      >
        <span className="e2e-strip-flag">{flagged ? <Icon name="flag" size={12} /> : null}</span>
        <span className="e2e-strip-bar">
          <span style={{ blockSize: `${height}%` }} />
        </span>
        <span className="e2e-strip-sign">
          {r.outcome === 'passed' ? null : <Icon name={outcomeIcon[r.outcome]} size={12} />}
        </span>
      </RouteLink>
    )}
  </Tooltip>
)

type PastStripProps = {
  results: readonly StripResult[]
  to: (result: StripResult) => string
  median: number | null
  first?: StripResult | null
}

/** The past results of a test as columns, the newest at the end: height for the duration, colour and sign for the result, a flag on the `first` of the present failures and a line at the `median`. A column opens `to`. */
export const PastStrip = ({ results, to, median, first = null }: PastStripProps) => {
  const now = useNow(RELATIVE_TICK_MS)
  const shown = results.slice(0, STRIP_RESULTS)
  const times = shown.flatMap((r) => r.duration_ms ?? [])
  const timed = times.some((t) => t > 0)
  const top = Math.max(1, ...times)
  const middle = median === null || !timed ? null : Math.min(100, (100 * median) / top)
  const oldest = shown.at(-1)
  const newest = shown[0]
  return (
    <figure className={timed ? 'e2e-strip' : 'e2e-strip is-timeless'}>
      <span className="e2e-strip-scale mono" aria-hidden>
        {timed ? <span style={{ insetBlockEnd: '100%' }}>{ms(top)}</span> : null}
        {middle !== null && median !== null && middle < 100 - NEAR ? (
          <span style={{ insetBlockEnd: `${middle}%` }}>{ms(median)}</span>
        ) : null}
      </span>
      <div className="e2e-strip-plot" aria-hidden style={{ ['--runs' as string]: shown.length }}>
        <span className="e2e-strip-lines">
          {timed ? <i style={{ insetBlockEnd: '100%' }} /> : null}
          {middle === null ? null : <i className="is-median" style={{ insetBlockEnd: `${middle}%` }} />}
          <i style={{ insetBlockEnd: 0 }} />
        </span>
        <div className="e2e-strip-runs">
          {shown.toReversed().map((r) => (
            <Column
              key={`${r.run_id}/${r.run_attempt}`}
              result={r}
              to={to(r)}
              flagged={sameResult(r, first)}
              height={timed ? Math.max(4, (100 * (r.duration_ms ?? 0)) / top) : 100}
            />
          ))}
        </div>
        <span className="e2e-strip-ends mono">
          <span>{oldest?.at ? relative(oldest.at, now) : ''}</span>
          <span>{shown.length > 1 && newest?.at ? relative(newest.at, now) : ''}</span>
        </span>
      </div>
      <figcaption className="visually-hidden">
        Of the newest {shown.length} results, {shown.filter((r) => r.outcome === 'failed').length} failed.{' '}
        {timed ? '' : 'None has a duration. '}The list has each one.
      </figcaption>
    </figure>
  )
}
