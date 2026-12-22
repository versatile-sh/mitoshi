import { bytes, duration } from '../../lib/format'
import { asRecord, list, num, numOrNull, str, type Json } from '../../model/read'

const results = [
  'exact',
  'partial',
  'restored',
  'missed',
  'not_restored',
  'saved',
  'kept',
  'not_saved',
] as const

/** What became of one cache: the first five are restores, the last three saves. */
export type CacheResult = (typeof results)[number]

/** One cache that a step restored, looked for or saved; the size and the time are null when the log does not say them. */
export type CacheUse = {
  step: number
  name: string
  action: string
  result: CacheResult
  key: string
  sizeBytes: number | null
  ms: number | null
}

const states = ['read', 'none', 'running', 'pending', 'gone', 'too_long', 'unread'] as const

/** Whether the log of a job could tell: `none` when no step of it can hold a cache, and its uses are complete only when it was `read`. */
export type CacheState = (typeof states)[number]

export type JobCaches = { jobId: number; name: string; state: CacheState; uses: CacheUse[] }

export type RunCaches = { jobs: JobCaches[]; pending: number; reason: string }

const use = (r: Json): CacheUse[] => {
  const result = results.find((x) => x === r.result)
  return result
    ? [
        {
          step: num(r.step),
          name: str(r.name),
          action: str(r.action),
          result,
          key: str(r.key),
          sizeBytes: numOrNull(r.size_bytes),
          ms: numOrNull(r.ms),
        },
      ]
    : []
}

/** Reads `GET /api/run/cache`. */
export const readRunCaches = (body: unknown): RunCaches => {
  const r = asRecord(body)
  return {
    jobs: list(r.jobs).map((j) => ({
      jobId: num(j.job_id),
      name: str(j.name),
      state: states.find((s) => s === j.state) ?? 'unread',
      uses: list(j.uses).flatMap(use),
    })),
    pending: num(r.pending),
    reason: str(r.reason),
  }
}

export type CacheLook = { text: string; tone: 'ok' | 'warn' | 'danger' | 'neutral'; why: string }

/** The word and the tone of each result; the word is always shown, so a colour never stands alone. */
export const cacheLook: Record<CacheResult, CacheLook> = {
  exact: { text: 'Cache hit', tone: 'ok', why: 'Restored with the key that was asked for.' },
  restored: {
    text: 'Cache hit',
    tone: 'ok',
    why: 'Restored; the log does not say whether it was the key that was asked for.',
  },
  partial: {
    text: 'Partial hit',
    tone: 'warn',
    why: 'Restored from an older cache, so what changed since then was done again.',
  },
  missed: { text: 'Cache miss', tone: 'danger', why: 'No cache was found, so everything was done again.' },
  not_restored: {
    text: 'Cache not restored',
    tone: 'danger',
    why: 'A cache was found and could not be restored.',
  },
  saved: { text: 'Cache saved', tone: 'neutral', why: 'Saved for the next run.' },
  kept: {
    text: 'Cache unchanged',
    tone: 'neutral',
    why: 'A cache with this key was there already, so nothing was saved.',
  },
  not_saved: {
    text: 'Cache not saved',
    tone: 'neutral',
    why: 'Nothing was saved: another job was saving the same key, or the save failed.',
  },
}

const weight: Record<CacheResult, number> = {
  missed: 0,
  not_restored: 1,
  partial: 2,
  restored: 3,
  exact: 4,
  not_saved: 5,
  saved: 6,
  kept: 7,
}

const worst = (uses: readonly CacheUse[]): CacheUse | null =>
  uses.toSorted((a, b) => weight[a.result] - weight[b.result])[0] ?? null

const usesOf = (r: RunCaches, jobId: number): CacheUse[] => r.jobs.find((j) => j.jobId === jobId)?.uses ?? []

/** What one step did with a cache, the worst of them when it had several, or null when it had none. */
export const cacheOfStep = (r: RunCaches, jobId: number, step: number): CacheUse | null =>
  worst(usesOf(r, jobId).filter((u) => u.step === step))

/** The worst restore of a job, or null when it restored nothing; a save never speaks for a job. */
export const cacheOfJob = (r: RunCaches, jobId: number): CacheUse | null =>
  worst(usesOf(r, jobId).filter((u) => weight[u.result] < weight.not_saved))

/** The size and the time of a use, as far as the log says them: `116 MB in 3.5s`. */
export const cacheSizeAndTime = (u: CacheUse): string => {
  const size = u.sizeBytes === null ? '' : bytes(u.sizeBytes)
  const time = u.ms === null ? '' : duration(u.ms / 1000)
  return size && time ? `${size} in ${time}` : size || time
}
