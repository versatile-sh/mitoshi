import { useMemo } from 'react'
import { useConfig } from '../../app/config'
import { useCompare } from '../../app/compare'
import { useTimeRange } from '../../app/range'
import { readVariables, useVariables } from '../../app/variables'
import { useNow } from '../../lib/now'
import type { RunSummary } from '../../model/types'
import { scopeRuns } from '../fleet/derive'
import { RUN_LIMIT, useHeldRuns, useRepoRunsQuery } from './api'
import { compareVerdict, oldestOf, previousSpan, type Span } from './compare'
import { bucketRuns, summarize, windowOf, type Bucket, type Summary } from './derive'

export type Comparison =
  | { state: 'off' }
  | { state: 'loading' }
  | { state: 'blocked'; reason: string }
  | {
      state: 'ready'
      previous: RunSummary[]
      summary: Summary
      buckets: Bucket[]
      shiftMs: number
      span: Span
    }

const iso = (ms: number): string => new Date(ms).toISOString()

const MINUTE = 60_000

const unfiltered = readVariables('')

/** Compares matching, sufficiently covered periods for the repository overview or filtered trends. */
export const useComparison = (
  repo: string,
  runs: RunSummary[],
  sizeMs: number,
  overview = false,
): Comparison => {
  const { mode } = useConfig()
  const time = useTimeRange()
  const vars = useVariables()
  const compare = useCompare()
  const wanted = (overview || compare) && mode !== 'demo'
  const now = useNow(wanted ? MINUTE : null)
  const win = useMemo(() => windowOf(time, now), [time, now])
  const span = useMemo(() => previousSpan(win), [win])
  const previousQuery = useRepoRunsQuery(
    { repo, since: iso(span.from), until: iso(span.to) },
    { skip: !wanted || !repo },
  )
  const held = useHeldRuns(repo, !wanted)
  const previous = useMemo(
    () =>
      scopeRuns(
        previousQuery.currentData ?? [],
        { ...(overview ? unfiltered : vars), repo: [repo] },
        { kind: 'custom', from: iso(span.from), to: iso(span.to - 1) },
        span.to,
      ),
    [previousQuery.currentData, vars, repo, span, overview],
  )
  const current = useMemo(() => summarize(runs), [runs])
  const before = useMemo(() => summarize(previous), [previous])
  const buckets = useMemo(() => bucketRuns(previous, sizeMs, span.from, span.to), [previous, sizeMs, span])
  if (!wanted) return { state: 'off' }
  if (previousQuery.currentData === undefined || held.currentData === undefined) {
    if (previousQuery.isError || held.isError)
      return { state: 'blocked', reason: 'The previous period could not be loaded.' }
    return { state: 'loading' }
  }
  if (runs.length >= RUN_LIMIT || previousQuery.currentData.length >= RUN_LIMIT)
    return {
      state: 'blocked',
      reason: 'One period reached the run limit. Choose a shorter range to compare.',
    }
  const verdict = compareVerdict({
    current,
    previous: before,
    previousSpan: span,
    oldestHeld: oldestOf(held.currentData),
  })
  if (!verdict.ok) return { state: 'blocked', reason: verdict.reason }
  return { state: 'ready', previous, summary: before, buckets, shiftMs: win.to - win.from, span }
}
