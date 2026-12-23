import { runHref } from '../../app/route'
import { DAY, bucketSize, floorTo, zoneOffset, type Axis } from '../../lib/chart/chartKit'
import type { RankRow, Series } from '../../lib/chart'
import { refClassOf } from '../../lib/refClass'
import { nameOf } from '../../lib/repo'
import { streamOf } from '../../lib/workflow'
import type { RunSummary } from '../../model/types'
import type { Tone } from '../../ui/Badge'
import type { FailureKind } from '../diagnosis/types'
import { csvOf, type CsvColumn } from '../fleet/csv'
import { redEpisodes } from '../trends/ci'
import { failedAt, failedRuns } from './fleetDerive'
import { countPlaces, placeAt, placesOf, ruleName, type Place } from './places'
import type { Cause, FailedJob, FailuresReport } from './report'

export const failKinds = [
  'test',
  'build',
  'lint',
  'infra',
  'permission',
  'dependency',
  'flaky',
  'other',
  'unread',
] as const

/** Why a run failed, in the few kinds a chart can tell apart: `flaky` when every cause also passed on the same commit, `unread` while nobody read the run. */
export type FailKind = (typeof failKinds)[number]

export const failKindLabel: Record<FailKind, string> = {
  test: 'Tests',
  build: 'Build',
  lint: 'Lint',
  infra: 'Infrastructure',
  permission: 'Permission',
  dependency: 'Dependency',
  flaky: 'Flaky',
  other: 'Other',
  unread: 'Not read yet',
}

export const failKindColor: Record<FailKind, string> = {
  test: 'var(--kind-test)',
  build: 'var(--kind-build)',
  lint: 'var(--kind-lint)',
  infra: 'var(--viz-1)',
  permission: 'var(--viz-2)',
  dependency: 'var(--viz-4)',
  flaky: 'var(--viz-3)',
  other: 'var(--muted)',
  unread: 'var(--line-strong)',
}

/** The tone of a kind as a badge: a warning when the code is not to blame, neutral when nobody knows. */
export const failKindTone: Record<FailKind, Tone> = {
  test: 'danger',
  build: 'danger',
  lint: 'danger',
  dependency: 'danger',
  permission: 'danger',
  infra: 'warn',
  flaky: 'warn',
  other: 'neutral',
  unread: 'neutral',
}

const chartKind: Record<FailureKind, FailKind> = {
  test: 'test',
  build: 'build',
  lint: 'lint',
  infra: 'infra',
  permission: 'permission',
  dependency: 'dependency',
  timeout: 'other',
  unknown: 'other',
  cancelled: 'other',
  gate: 'other',
}

const weight: Record<FailureKind, number> = {
  test: 0,
  build: 1,
  lint: 2,
  dependency: 3,
  permission: 4,
  infra: 5,
  timeout: 6,
  unknown: 7,
  cancelled: 8,
  gate: 9,
}

export type RowHit = { cause: Cause; jobs: string[]; lines: number[]; flaky: boolean }

/** One failed run with what is known of why it failed; `red` says that its workflow is still red on the default branch. */
export type FailedRow = {
  run: RunSummary
  at: string
  read: boolean
  red: boolean
  kind: FailKind
  jobs: FailedJob[]
  hits: RowHit[]
}

const mainHit = (hits: readonly RowHit[]): RowHit | undefined =>
  hits.toSorted(
    (a, b) =>
      Number(a.flaky) - Number(b.flaky) ||
      Number(a.cause.kind === 'gate') - Number(b.cause.kind === 'gate') ||
      b.jobs.length - a.jobs.length ||
      weight[a.cause.kind] - weight[b.cause.kind],
  )[0]

const kindOf = (read: boolean, hits: readonly RowHit[]): FailKind => {
  if (!read) return 'unread'
  const main = mainHit(hits)
  return !main ? 'other' : main.flaky ? 'flaky' : chartKind[main.cause.kind]
}

const keyOf = (r: { repo: string; id: number; attempt: number }): string => `${r.repo}/${r.id}/${r.attempt}`

/** What tells one failed run from another. */
export const runKey = ({ run }: Pick<FailedRow, 'run'>): string => keyOf(run)

/** The address of a failed run, at what failed. */
export const failuresOf = ({ repo, id, attempt }: RunSummary): string =>
  runHref({ repo, id, attempt }, { tab: 'failures' })

/** The failed runs of the list, newest first, joined with what the server knows about each. */
export const rowsOf = (runs: RunSummary[], report: FailuresReport | undefined): FailedRow[] => {
  const known = new Map((report?.runs ?? []).map((r) => [keyOf(r), r]))
  const red = new Set(
    redEpisodes(runs)
      .filter((e) => e.endedAt === null)
      .map((e) => `${e.repo}\u0000${e.stream}`),
  )
  const seen = new Set<string>()
  return failedRuns(runs).map((run): FailedRow => {
    const k = known.get(keyOf(run))
    const hits = (k?.hits ?? []).flatMap((h): RowHit[] => {
      const cause = report?.causes[h.cause]
      return cause ? [{ cause, jobs: h.jobs, lines: h.lines, flaky: h.flaky }] : []
    })
    const read = k?.read === true
    const stream = `${run.repo}\u0000${streamOf(run)}`
    const newest = refClassOf(run) === 'default' && !seen.has(stream)
    if (newest) seen.add(stream)
    return {
      run,
      at: failedAt(run),
      read,
      red: newest && red.has(stream),
      kind: kindOf(read, hits),
      jobs: k?.jobs ?? [],
      hits,
    }
  })
}

/** A cause in its shortest true words: the test when one failed, else what the logs say. */
export const causeName = (c: Cause): string => c.test || c.title

/** What tells one cause from another: the rule of a linter, else the test or the words. The file is no part of it: the same thing wrong in several files is one cause. */
export const causeId = (c: Cause): string =>
  [c.kind, c.repo, c.tool, ...(c.rule ? ['rule', c.rule] : [c.test, c.title])].join('/')

/** A cause with what its hits say: `name` is its shortest true words and `title` all of them. `places` are those of a rule that was broken at more than one. */
export type FoundCause = {
  id: string
  cause: Cause
  name: string
  title: string
  places: Place[]
  jobs: string[]
}

const describe = (cause: Cause, hits: readonly RowHit[]): FoundCause => {
  const places = cause.rule ? placesOf(hits) : []
  const rule = countPlaces(places) > 1 ? ruleName(cause.rule, places) : ''
  return {
    id: causeId(cause),
    cause,
    name: rule || causeName(cause),
    title: rule || cause.title,
    places: rule ? places : [],
    jobs: [...new Set(hits.flatMap((h) => h.jobs))],
  }
}

/** Hits as causes, each once: the same thing in several files or jobs is one, and so are the places of one rule. */
export const foundIn = (hits: readonly RowHit[]): FoundCause[] => {
  const groups = new Map<string, RowHit[]>()
  for (const hit of hits) {
    const id = causeId(hit.cause)
    const group = groups.get(id)
    if (group) group.push(hit)
    else groups.set(id, [hit])
  }
  return [...groups.values()].flatMap((group) => (group[0] ? [describe(group[0].cause, group)] : []))
}

/** The first thing to say about why a run failed: its main cause. */
export const reasonOf = (row: FailedRow): FoundCause | null => {
  const main = mainHit(row.hits)?.cause
  if (!main) return null
  const id = causeId(main)
  return describe(
    main,
    row.hits.filter((h) => causeId(h.cause) === id),
  )
}

/** One line of the list of causes; `files` are all those it was found in. */
export type CauseRow = FoundCause & {
  files: string[]
  kind: FailKind
  rows: FailedRow[]
  repos: string[]
  branches: number
  prs: number
}

const count = (xs: readonly string[]): number => new Set(xs).size

const branchOf = (r: FailedRow): string => `${r.run.repo}\u0000${r.run.branch ?? ''}`

/** The causes behind the rows, the one that failed most runs first, each counted once per run; what was found in several files is one cause, and so are the places of one rule. */
export const causesOf = (rows: readonly FailedRow[]): CauseRow[] => {
  const groups = new Map<string, { cause: Cause; rows: Set<FailedRow>; hits: RowHit[] }>()
  for (const row of rows)
    for (const hit of row.hits) {
      const id = causeId(hit.cause)
      const group = groups.get(id) ?? { cause: hit.cause, rows: new Set(), hits: [] }
      group.rows.add(row)
      group.hits.push(hit)
      groups.set(id, group)
    }
  return [...groups.values()]
    .map(({ cause, rows: failed, hits }): CauseRow => {
      const hit = [...failed]
      return Object.assign(describe(cause, hits), {
        files: [...new Set(hits.map((h) => h.cause.file).filter(Boolean))],
        kind: hits.every((h) => h.flaky) ? ('flaky' as const) : chartKind[cause.kind],
        rows: hit,
        repos: [...new Set(hit.map((r) => r.run.repo))],
        branches: count(hit.map(branchOf)),
        prs: count(hit.filter((r) => refClassOf(r.run) === 'pr').map(branchOf)),
      })
    })
    .toSorted(
      (a, b) =>
        Number(a.cause.kind === 'gate') - Number(b.cause.kind === 'gate') ||
        b.rows.length - a.rows.length ||
        (b.rows[0]?.at ?? '').localeCompare(a.rows[0]?.at ?? '') ||
        a.id.localeCompare(b.id),
    )
}

export const mostBy = ['jobs', 'steps', 'tests'] as const
export type MostBy = (typeof mostBy)[number]

const namesOf = (row: FailedRow, by: MostBy): string[] => {
  if (by === 'jobs') return row.jobs.map((j) => j.name)
  if (by === 'steps') return row.jobs.map((j) => j.step)
  return row.hits.flatMap((h) => (h.cause.kind === 'test' ? [causeName(h.cause)] : []))
}

/** The jobs, steps or tests that failed most runs, one count per run; the same name in two repositories is two bars. */
export const mostOf = (rows: readonly FailedRow[], by: MostBy): RankRow[] => {
  const counts = new Map<string, RankRow>()
  for (const row of rows)
    for (const label of new Set(namesOf(row, by).filter(Boolean))) {
      const id = `${row.run.repo}:${label}`
      const was = counts.get(id)
      counts.set(id, { id, label, note: nameOf(row.run.repo), value: (was?.value ?? 0) + 1 })
    }
  return [...counts.values()].toSorted((a, b) => b.value - a.value || a.id.localeCompare(b.id))
}

export const weekdays = ['Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat', 'Sun']
export const hours = Array.from({ length: 24 }, (_, h) => String(h).padStart(2, '0'))

/** The weekday (0 is Monday) and the hour a run failed at, on the clock of `zone`. */
export const slotOf = (row: FailedRow, zone: string): string => {
  const ms = Date.parse(row.at)
  const wall = new Date(ms + zoneOffset(ms, zone))
  return `${(wall.getUTCDay() + 6) % 7}-${wall.getUTCHours()}`
}

/** How many runs failed at each hour of each weekday. */
export const rhythmOf = (rows: readonly FailedRow[], zone: string): number[][] => {
  const counts = new Map<string, number>()
  for (const row of rows) {
    const slot = slotOf(row, zone)
    counts.set(slot, (counts.get(slot) ?? 0) + 1)
  }
  return weekdays.map((_, day) => hours.map((__, hour) => counts.get(`${day}-${hour}`) ?? 0))
}

export type Stack = { axis: Axis; size: number; series: Series[] }

const DAILY = 3 * DAY

/** The failed runs by kind over the window, by day from three days up and by a shorter step under that. */
export const stackOf = (
  rows: readonly FailedRow[],
  span: { from: number; to: number },
  zone: string,
): Stack => {
  const size = span.to - span.from >= DAILY ? DAY : bucketSize(span.to - span.from)
  const from = floorTo(span.from, size, zone)
  const n = Math.max(1, Math.ceil((span.to - from) / size))
  const series = failKinds.flatMap((kind): Series[] => {
    const values = Array.from({ length: n }, () => 0)
    for (const row of rows) {
      if (row.kind !== kind) continue
      const i = Math.min(n - 1, Math.max(0, Math.floor((Date.parse(row.at) - from) / size)))
      values[i] = (values[i] ?? 0) + 1
    }
    return values.some((v) => v > 0)
      ? [{ key: kind, label: failKindLabel[kind], color: failKindColor[kind], values }]
      : []
  })
  return { axis: { from, to: from + n * size }, size, series }
}

/** The filters of the page, kept in its address: `slot` is an hour of a weekday and `most` one job, step or test. */
export type FailFilter = {
  view: 'causes' | 'runs'
  kinds: FailKind[]
  red: boolean
  over: 'days' | 'hours'
  by: MostBy
  most: string
  slot: string
}

export const noFailFilter = { kinds: [], red: false, most: '', slot: '' } satisfies Partial<FailFilter>

export const readFailFilter = (q: URLSearchParams): FailFilter => ({
  view: q.get('view') === 'runs' ? 'runs' : 'causes',
  kinds: failKinds.filter((k) => q.getAll('kind').includes(k)),
  red: q.get('red') === '1',
  over: q.get('over') === 'hours' ? 'hours' : 'days',
  by: mostBy.find((b) => b === q.get('by')) ?? 'jobs',
  most: q.get('most') ?? '',
  slot: /^[0-6]-(1?\d|2[0-3])$/.exec(q.get('slot') ?? '')?.[0] ?? '',
})

/** Writes the given filters into the address; one at its default leaves nothing behind. */
export const writeFailFilter = (q: URLSearchParams, next: Partial<FailFilter>): void => {
  const put = (key: string, value: string | undefined, plain: string): void => {
    if (value === undefined) return
    if (value === plain) q.delete(key)
    else q.set(key, value)
  }
  put('view', next.view, 'causes')
  put('red', next.red === undefined ? undefined : next.red ? '1' : '', '')
  put('over', next.over, 'days')
  put('by', next.by, 'jobs')
  put('most', next.most, '')
  put('slot', next.slot, '')
  if (next.kinds) {
    q.delete('kind')
    for (const k of next.kinds) q.append('kind', k)
  }
}

export const isFailFiltered = (f: FailFilter): boolean =>
  f.kinds.length > 0 || f.red || f.most !== '' || f.slot !== ''

/** The rows the filters keep; `except` leaves one out, so a chart is not narrowed by the filter it sets. */
export const filterRows = (
  rows: readonly FailedRow[],
  f: FailFilter,
  zone: string,
  except?: 'kinds' | 'most' | 'slot',
): FailedRow[] =>
  rows.filter(
    (row) =>
      (!f.red || row.red) &&
      (except === 'kinds' || f.kinds.length === 0 || f.kinds.includes(row.kind)) &&
      (except === 'slot' || f.slot === '' || slotOf(row, zone) === f.slot) &&
      (except === 'most' ||
        f.most === '' ||
        namesOf(row, f.by).some((name) => `${row.run.repo}:${name}` === f.most)),
  )

const runColumns: readonly CsvColumn<FailedRow>[] = [
  ['repository', (r) => r.run.repo],
  ['workflow', (r) => r.run.workflow],
  ['run', (r) => r.run.number ?? r.run.id],
  ['attempt', (r) => r.run.attempt],
  ['title', (r) => r.run.title],
  ['branch', (r) => r.run.branch],
  ['event', (r) => r.run.event],
  ['actor', (r) => r.run.actor],
  ['failed_at', (r) => r.at],
  ['duration_s', (r) => r.run.duration_s],
  ['kind', (r) => failKindLabel[r.kind]],
  ['cause', (r) => reasonOf(r)?.title],
  ['jobs', (r) => r.jobs.map((j) => j.name).join(' ')],
  ['url', (r) => r.run.url],
]

/** The failed runs of a list as CSV, with the main cause of each. */
export const failedRunsCsv = (rows: readonly FailedRow[]): string => csvOf(runColumns, rows)

const causeColumns: readonly CsvColumn<CauseRow>[] = [
  ['kind', (c) => failKindLabel[c.kind]],
  ['repositories', (c) => c.repos.join(' ')],
  ['tool', (c) => c.cause.tool],
  ['cause', (c) => c.title],
  ['test', (c) => c.cause.test],
  ['file', (c) => (c.places.length > 0 ? c.places.map(placeAt) : c.files).join(' ')],
  ['runs', (c) => c.rows.length],
  ['branches', (c) => c.branches],
  ['pull_requests', (c) => c.prs],
  ['jobs', (c) => c.jobs.join(' ')],
  ['first_failed', (c) => c.rows.at(-1)?.at],
  ['last_failed', (c) => c.rows[0]?.at],
  ['message', (c) => (c.places.length > 0 ? '' : c.cause.message)],
]

/** The causes of a list as CSV, in its order. */
export const causesCsv = (causes: readonly CauseRow[]): string => csvOf(causeColumns, causes)
