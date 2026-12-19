import { useMemo } from 'react'
import { useConfig } from '../../app/config'
import { useCompare } from '../../app/compare'
import { useTimeRange } from '../../app/range'
import { useVariables } from '../../app/variables'
import type { RunSummary } from '../../model/types'
import { scopeRuns } from '../fleet/derive'
import { useHeldRuns, useRepoRunsQuery } from './api'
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

/** The previous period of the same length, fetched only while the URL asks for it, with the verdict on whether comparing is honest. */
export const useComparison = (repo: string, runs: RunSummary[], sizeMs: number): Comparison => {
  const { mode } = useConfig()
  const time = useTimeRange()
  const vars = useVariables()
  const wanted = useCompare() && mode !== 'demo'
  const win = useMemo(() => windowOf(time, Math.floor(Date.now() / MINUTE) * MINUTE), [time])
  const span = useMemo(() => previousSpan(win), [win])
  const previousQuery = useRepoRunsQuery(
    { repo, since: iso(span.from), until: iso(span.to) },
    { skip: !wanted || !repo },
  )
  const held = useHeldRuns(repo, !wanted)
  const previous = useMemo(
    () =>
      scopeRuns(
        previousQuery.data ?? [],
        { ...vars, repo: [repo] },
        { kind: 'custom', from: iso(span.from), to: iso(span.to) },
        Date.now(),
      ),
    [previousQuery.data, vars, repo, span],
  )
  const current = useMemo(() => summarize(runs), [runs])
  const before = useMemo(() => summarize(previous), [previous])
  const buckets = useMemo(() => bucketRuns(previous, sizeMs, span.from, span.to), [previous, sizeMs, span])
  if (!wanted) return { state: 'off' }
  if (previousQuery.data === undefined || held.data === undefined) {
    if (previousQuery.isError || held.isError)
      return { state: 'blocked', reason: 'The previous period could not be loaded.' }
    return { state: 'loading' }
  }
  const verdict = compareVerdict({
    current,
    previous: before,
    previousSpan: span,
    oldestHeld: oldestOf(held.data),
  })
  if (!verdict.ok) return { state: 'blocked', reason: verdict.reason }
  return { state: 'ready', previous, summary: before, buckets, shiftMs: win.to - win.from, span }
}
