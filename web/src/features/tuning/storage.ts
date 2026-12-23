import { bytes, count, plural } from '../../lib/format'
import { asRecord, list, num, numOrNull, str, type Json } from '../../model/read'
import { readReads, readSampled, type Reads, type Sampled } from '../performance/reads'
import { readSuggestion, type Suggestion } from './report'

/** What one repository keeps in caches, against the size at which GitHub starts to evict. */
export type RepoUsage = {
  repo: string
  count: number
  sizeBytes: number
  limitBytes: number
  usedPct: number
}

/** The caches whose keys differ only in their hash; `neverUsed` counts those older than a day that no run restored. */
export type CacheFamily = {
  name: string
  entries: number
  refs: number
  sizeBytes: number
  neverUsed: number
  neverUsedBytes: number
  lastUsedAt: string
}

export type Caches = {
  count: number
  sizeBytes: number
  limitBytes: number
  limitKnown: boolean
  usedPct: number
  listed: number
  whole: boolean
  neverUsed: number
  neverUsedBytes: number
  copies: number
  copiesBytes: number
  perDayBytes: number
  lifeDays: number | null
  families: CacheFamily[]
}

/** The artifacts whose names differ only in a number or a hash; `keptBytes` is what they settle at at the present pace. */
export type ArtifactFamily = {
  name: string
  entries: number
  sizeBytes: number
  largestBytes: number
  retentionDays: number
  perDayBytes: number
  keptBytes: number
}

export type Artifacts = {
  count: number
  listed: number
  whole: boolean
  sizeBytes: number
  days: number
  families: ArtifactFamily[]
}

/** What the cache of a job costs it against what it saves; null while its runs do not show both a hit and a miss. */
export type CachePay = {
  workflow: string
  job: string
  runner: string
  jobs: number
  restoreS: number
  saveS: number
  withS: number | null
  withoutS: number | null
  hitPct: number | null
  netS: number | null
}

export type StorageReport = {
  usage: RepoUsage[]
  usageReads: Reads
  repo: string
  caches: Caches | null
  cachesReason: string
  artifacts: Artifacts | null
  artifactsReason: string
  pays: CachePay[]
  suggestions: Suggestion[]
  coverage: Sampled
  pending: number
}

const caches = (v: unknown): Caches | null => {
  if (!v) return null
  const r = asRecord(v)
  return {
    count: num(r.count),
    sizeBytes: num(r.size_bytes),
    limitBytes: num(r.limit_bytes),
    limitKnown: r.limit_known === true,
    usedPct: num(r.used_pct),
    listed: num(r.listed),
    whole: r.whole === true,
    neverUsed: num(r.never_used),
    neverUsedBytes: num(r.never_used_bytes),
    copies: num(r.copies),
    copiesBytes: num(r.copies_bytes),
    perDayBytes: num(r.per_day_bytes),
    lifeDays: numOrNull(r.life_days),
    families: list(r.families).map((f) => ({
      name: str(f.name),
      entries: num(f.entries),
      refs: num(f.refs),
      sizeBytes: num(f.size_bytes),
      neverUsed: num(f.never_used),
      neverUsedBytes: num(f.never_used_bytes),
      lastUsedAt: str(f.last_used_at),
    })),
  }
}

const artifacts = (v: unknown): Artifacts | null => {
  if (!v) return null
  const r = asRecord(v)
  return {
    count: num(r.count),
    listed: num(r.listed),
    whole: r.whole === true,
    sizeBytes: num(r.size_bytes),
    days: num(r.days),
    families: list(r.families).map((f) => ({
      name: str(f.name),
      entries: num(f.entries),
      sizeBytes: num(f.size_bytes),
      largestBytes: num(f.largest_bytes),
      retentionDays: num(f.retention_days),
      perDayBytes: num(f.per_day_bytes),
      keptBytes: num(f.kept_bytes),
    })),
  }
}

const pay = (r: Json): CachePay => ({
  workflow: str(r.workflow),
  job: str(r.job),
  runner: str(r.class),
  jobs: num(r.jobs),
  restoreS: num(r.restore_s),
  saveS: num(r.save_s),
  withS: numOrNull(r.with_s),
  withoutS: numOrNull(r.without_s),
  hitPct: numOrNull(r.hit_pct),
  netS: numOrNull(r.net_s),
})

/** Reads `GET /api/tuning/storage`. */
export const readStorage = (body: unknown): StorageReport => {
  const r = asRecord(body)
  return {
    usage: list(r.usage).map((u) => ({
      repo: str(u.repo),
      count: num(u.count),
      sizeBytes: num(u.size_bytes),
      limitBytes: num(u.limit_bytes),
      usedPct: num(u.used_pct),
    })),
    usageReads: readReads(r.usage_reads),
    repo: str(r.repo),
    caches: caches(r.caches),
    cachesReason: str(r.caches_reason),
    artifacts: artifacts(r.artifacts),
    artifactsReason: str(r.artifacts_reason),
    pays: list(r.pays).map(pay),
    suggestions: list(r.suggestions).map(readSuggestion),
    coverage: readSampled(r.coverage),
    pending: num(r.pending),
  }
}

const least = {
  artifacts: 'at least 100 MB of artifacts',
  caches: '200 MB of caches that no run restored',
}

/** What to say when no change frees storage: that none is worth it only of what could be read. */
export const nothingToFree = ({
  caches: c,
  artifacts: a,
}: Pick<StorageReport, 'caches' | 'artifacts'>): { title: string; why: string } => {
  if (Boolean(c) === Boolean(a))
    return {
      title: c
        ? 'No storage is worth freeing'
        : 'Nothing to say before the caches and the artifacts are read',
      why: `A change is listed when it frees ${least.artifacts}, or ${least.caches}.`,
    }
  const [read, unread] = c ? (['caches', 'artifacts'] as const) : (['artifacts', 'caches'] as const)
  return {
    title: `Nothing to free among the ${read}`,
    why: `A change is listed when it frees ${least[read]}. The ${unread} could not be read, so nothing is said of them.`,
  }
}

/** What the artifacts of a repository are, and the size they settle at when that is clearly more than they take today. */
export const artifactsNote = (a: Artifacts): string => {
  const listed = `${plural(a.listed, 'artifact')}${a.whole ? '' : ` of ${count(a.count)}, the newest`}`
  const settled = a.families.reduce((sum, f) => sum + f.keptBytes, 0)
  return settled > a.sizeBytes * 1.1 ? `${listed}, settling at ${bytes(settled)}` : listed
}

/** How close a repository is to losing caches: from 80% it is near, from 100% GitHub evicts the ones used longest ago. */
export const fullness = (usedPct: number): { text: string; tone: 'ok' | 'warn' | 'danger' } =>
  usedPct >= 100
    ? { text: 'Evicting', tone: 'danger' }
    : usedPct >= 80
      ? { text: 'Near the limit', tone: 'warn' }
      : { text: 'Has room', tone: 'ok' }

/** Whether a cache is worth its time, in a few words. */
export const payText = (p: CachePay): { text: string; tone: 'ok' | 'danger' | 'neutral' } => {
  if (p.netS === null) return { text: 'Not known', tone: 'neutral' }
  if (Math.abs(p.netS) < 1) return { text: 'Even', tone: 'neutral' }
  return p.netS > 0 ? { text: 'Pays', tone: 'ok' } : { text: 'Costs time', tone: 'danger' }
}

/** The jobs whose verdict is known first, each group in its order. */
export const paysFirst = (pays: readonly CachePay[]): CachePay[] =>
  pays.toSorted((a, b) => Number(a.netS === null) - Number(b.netS === null))

/** Where a cache was weighed: the workflow, and the runner when the job uses more than one. */
export const placeOfPay = (p: CachePay, pays: readonly CachePay[]): string => {
  const several = pays.some((o) => o.workflow === p.workflow && o.job === p.job && o.runner !== p.runner)
  return several ? `${p.workflow}, ${p.runner}` : p.workflow
}

/** Whether the answer holds neither a cache nor an artifact, of any repository. */
export const isWithoutStorage = (s: StorageReport): boolean =>
  s.usage.length === 0 && s.caches === null && s.artifacts === null

/** The reads of an answer without storage that the server tries again by itself. A missing permission is not one: the page names it and links to what the token must read. */
export const lateStorage = (s: StorageReport): Reads | null =>
  isWithoutStorage(s) && s.usageReads.retryAfterS > 0 ? s.usageReads : null
