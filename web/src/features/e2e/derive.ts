import type { TestFilter, TestsFocus, TestView } from '../../app/route'
import { duration, plural } from '../../lib/format'
import { own } from '../../lib/own'
import type { Tone } from '../../ui'
import {
  outcomes,
  type CoverageNote,
  type E2EMedia,
  type E2ERun,
  type E2ESpec,
  type E2ETest,
  type E2ETimeline,
  type FailureAge,
  type FailureGroup,
  type Framework,
  type Lane,
  type Outcome,
  type AttemptStatus,
  type Shards,
  type Span,
  type Totals,
} from './types'

export const outcomeLabel: Record<Outcome, string> = {
  failed: 'Failed',
  flaky: 'Flaky',
  not_run: 'Not run',
  skipped: 'Skipped',
  passed: 'Passed',
}

export const outcomeTone: Record<Outcome, Tone> = {
  failed: 'danger',
  flaky: 'warn',
  not_run: 'neutral',
  skipped: 'neutral',
  passed: 'ok',
}

export const attemptLabel: Record<AttemptStatus, string> = {
  passed: 'Passed',
  failed: 'Failed',
  timed_out: 'Timed out',
  interrupted: 'Interrupted',
  skipped: 'Skipped',
}

export const attemptOutcome: Record<AttemptStatus, Outcome> = {
  passed: 'passed',
  failed: 'failed',
  timed_out: 'failed',
  interrupted: 'not_run',
  skipped: 'skipped',
}

export const frameworkLabel = { playwright: 'Playwright', cypress: 'Cypress' } as const

/** The words for a fact no report could tell; it is never a zero. */
export const UNKNOWN = 'not available'

/** Milliseconds for a reader: `820ms`, `4.2s`, then minutes; null when the report has none. */
export const ms = (v: number | null): string => {
  if (v === null) return UNKNOWN
  if (v < 1000) return `${Math.round(v)}ms`
  return v < 10_000 ? `${(v / 1000).toFixed(1)}s` : duration(v / 1000)
}

/** A share from 0 to 1 as whole percent, or null when it could not be measured. */
export const share = (v: number | null): string => (v === null ? UNKNOWN : `${Math.round(v * 100)}%`)

/** A count, or the words for one the report cannot tell. */
export const count = (v: number | null): string => (v === null ? UNKNOWN : String(v))

export const titleOf = (t: { title_path: string[] }): string => t.title_path.at(-1) ?? 'Untitled test'

export const suiteOf = (t: { title_path: string[] }): string => t.title_path.slice(0, -1).join(' › ')

/** The one result that stands for many tests: a failure first, then a flaky one, then passed; skipped tests never hide the ones that passed. */
export const verdict = (t: Totals): Outcome => {
  if (t.failed > 0) return 'failed'
  if (t.flaky) return 'flaky'
  if (t.passed > 0) return 'passed'
  return t.not_run ? 'not_run' : 'skipped'
}

const spell = (t: Totals, of: readonly Outcome[]): string =>
  of
    .filter((o) => (t[o] ?? 0) > 0)
    .map((o) => `${t[o]} ${outcomeLabel[o].toLowerCase()}`)
    .join(', ')

/** Every count that is not zero, in words. */
export const totalsText = (t: Totals): string => spell(t, outcomes) || 'no test'

/** Only the counts that need attention, or how many passed when there is none. */
export const notableText = (t: Totals): string =>
  spell(t, ['failed', 'flaky', 'not_run']) || spell(t, ['passed', 'skipped']) || 'no test'

/** The view the Tests tab opens on: the causes when something failed, else the specs. */
export const viewOf = (run: E2ERun, asked: TestView | undefined): TestView =>
  asked ?? (run.totals.failed > 0 ? 'causes' : 'specs')

/** The tool an address opens: the one it names, else the one whose tests hold the test it names; undefined leaves the choice to the page. */
export const toolOf = (
  runs: readonly E2ERun[],
  { tool, test }: Pick<TestsFocus, 'tool' | 'test'>,
): string | undefined =>
  tool ?? (test ? runs.find((r) => r.tests.some((t) => t.id === test))?.framework : undefined)

const picked = (want: string[] | undefined, has: readonly string[]): boolean =>
  !want?.length || has.some((v) => want.includes(v))

export const matches = (t: E2ETest, f: TestFilter): boolean => {
  const q = f.q?.trim().toLowerCase() ?? ''
  return (
    picked(f.outcome, [t.outcome]) &&
    picked(f.project, [t.project]) &&
    picked(f.spec, [t.spec]) &&
    picked(f.tag, t.tags) &&
    (!q || `${t.title_path.join(' ')} ${t.spec}`.toLowerCase().includes(q))
  )
}

export const isFiltered = (f: TestFilter): boolean =>
  Boolean(f.outcome?.length || f.project?.length || f.spec?.length || f.tag?.length || f.q)

const rank = (o: Outcome): number => outcomes.indexOf(o)

/** Tests worst outcome first, then slowest first. */
export const worstTests = (tests: readonly E2ETest[]): E2ETest[] =>
  tests.toSorted((a, b) => rank(a.outcome) - rank(b.outcome) || b.duration_ms - a.duration_ms)

export type Cause = {
  id: string
  message: string
  age: FailureAge | null
  tests: E2ETest[]
}

const ageOf = (tests: readonly E2ETest[]): FailureAge | null => {
  const ages = tests.map((t) => t.failure).filter((a) => a !== null)
  if (ages.includes('new')) return 'new'
  return ages.includes('known') ? 'known' : (ages[0] ?? null)
}

const causeRank = (c: Cause): number =>
  (c.tests.some((t) => t.outcome === 'failed') ? 0 : 4) + (c.age === 'new' ? 0 : c.age === 'known' ? 2 : 1)

/** The causes of a run with the tests each one broke: failures before flaky tests, new before known, larger first; a failed test without a cause gets one of its own at the end. */
export const causesOf = (groups: readonly FailureGroup[], tests: readonly E2ETest[]): Cause[] => {
  const byId = new Map(tests.map((t) => [t.id, t]))
  const causes = groups
    .map((g): Cause => {
      const broken = worstTests(g.tests.flatMap((id) => byId.get(id) ?? []))
      return { id: g.id, message: g.message, age: ageOf(broken), tests: broken }
    })
    .filter((c) => c.tests.length > 0)
    .toSorted((a, b) => causeRank(a) - causeRank(b) || b.tests.length - a.tests.length)
  const covered = new Set(causes.flatMap((c) => c.tests.map((t) => t.id)))
  const rest = tests.filter((t) => t.outcome === 'failed' && !covered.has(t.id))
  return rest.length ? [...causes, { id: '', message: '', age: ageOf(rest), tests: rest }] : causes
}

export type SpecRow = { path: string; projects: string[]; duration_ms: number; totals: Totals }

const plus = (a: number | null, b: number | null): number | null => (a === null || b === null ? null : a + b)

/** One row per spec file over its projects, worst first; a count one project cannot tell stays unknown. */
export const specRows = (specs: readonly E2ESpec[], f: TestFilter): SpecRow[] => {
  const rows = new Map<string, SpecRow>()
  for (const s of specs) {
    if (!picked(f.project, [s.project]) || !picked(f.spec, [s.path])) continue
    const row = rows.get(s.path)
    rows.set(s.path, {
      path: s.path,
      projects: [...(row?.projects ?? []), s.project],
      duration_ms: (row?.duration_ms ?? 0) + s.duration_ms,
      totals: row
        ? {
            tests: row.totals.tests + s.totals.tests,
            passed: row.totals.passed + s.totals.passed,
            failed: row.totals.failed + s.totals.failed,
            flaky: plus(row.totals.flaky, s.totals.flaky),
            skipped: row.totals.skipped + s.totals.skipped,
            not_run: plus(row.totals.not_run, s.totals.not_run),
          }
        : s.totals,
    })
  }
  return [...rows.values()].toSorted(
    (a, b) =>
      b.totals.failed - a.totals.failed ||
      (b.totals.flaky ?? 0) - (a.totals.flaky ?? 0) ||
      b.duration_ms - a.duration_ms,
  )
}

/** The failed test before and after the one on screen, in the order the causes list them, and its place among them. */
export const failureStep = (
  tests: readonly E2ETest[],
  groups: readonly FailureGroup[],
  id: string,
): { at: number; total: number; prev: string | null; next: string | null } => {
  const failed = [
    ...new Set(
      causesOf(groups, tests)
        .flatMap((c) => c.tests)
        .filter((t) => t.outcome === 'failed')
        .map((t) => t.id),
    ),
  ]
  const at = failed.indexOf(id)
  const from = at === -1 ? -1 : at
  return {
    at: at + 1,
    total: failed.length,
    prev: at > 0 ? (failed[at - 1] ?? null) : null,
    next: failed[from + 1] ?? null,
  }
}

export type Comparison = {
  id: string
  expected: E2EMedia | null
  actual: E2EMedia | null
  diff: E2EMedia | null
}

/** Splits the media of an attempt into visual comparisons, viewable items and files to download. */
export const splitMedia = (
  media: readonly E2EMedia[],
): { comparisons: Comparison[]; views: E2EMedia[]; files: E2EMedia[] } => {
  const groups = new Map<string, Comparison>()
  const views: E2EMedia[] = []
  const files: E2EMedia[] = []
  for (const m of media) {
    if (m.kind === 'image' && m.group && m.role) {
      const c = groups.get(m.group) ?? { id: m.group, expected: null, actual: null, diff: null }
      groups.set(m.group, { ...c, [m.role]: m })
    } else if (m.kind === 'image' || m.kind === 'video') views.push(m)
    else files.push(m)
  }
  return { comparisons: [...groups.values()], views, files }
}

const mediaReason: Record<string, string> = {
  expired: 'GitHub has deleted this artifact. Raise retention-days on the upload step to keep it longer.',
  missing: 'The report names this file, but no artifact of the run holds it. Upload the test-results folder.',
  ambiguous: 'Several artifacts hold a file with this name, so the right one is not known.',
  too_large: 'This file is over the size limit. Download the artifact on GitHub.',
  disabled: 'This server does not serve test media.',
  embedded: 'This file is stored inside the report. Upload it as a file to see it here.',
}

export const whyUnavailable = (m: E2EMedia): string =>
  own(mediaReason, m.reason) ?? 'This file cannot be shown.'

const noteText: Record<string, (c: CoverageNote) => string> = {
  too_large: (c) => `${c.artifact || 'An artifact'} is over the size limit and was not read.`,
  too_many_entries: (c) => `${c.artifact || 'An artifact'} holds too many files and was not read.`,
  too_many_artifacts: () => 'The run has more artifacts than are read, so some results may be absent.',
  expired: (c) => `${c.artifact || 'An artifact'} expired before it was read.`,
  unknown_format: (c) => `${c.artifact || 'An artifact'} has a report format that is not known.`,
  unknown_version: (c) => `${c.artifact || 'A report'} comes from a version that is not known yet.`,
  failed: (c) => `${c.artifact || 'An artifact'} could not be read.`,
  truncated: (c) =>
    `The list was cut${c.count ? `: ${c.count} more ${c.count === 1 ? 'was' : 'were'} left out` : ''}.`,
  duplicate_test: (c) =>
    `${c.count ? plural(c.count, 'test') : 'Some tests'} ran on more than one machine; the worst result counts.`,
  other_attempt: () => 'Reports from another attempt of this run were left out.',
  only_failures: () => 'The report lists failures only, so passed tests are not counted.',
}

/** What the scan left out, in words; a missing shard is told by `missingText`. */
export const coverageText = (c: CoverageNote): string | null =>
  c.reason === 'missing_shard' ? null : (own(noteText, c.reason)?.(c) ?? null)

/** The notes to show beside one tool: its own and those of the whole run. */
export const notesFor = (notes: readonly CoverageNote[], framework: Framework): CoverageNote[] =>
  notes.filter((c) => c.framework === null || c.framework === framework)

/** The pattern that reads an artifact and the ones beside it: each number in its name becomes a star. */
export const globOf = (name: string): string => {
  const glob = name.replace(/\[/g, '\\[').replace(/\d+(?:[.-]\d+)*/g, '*')
  return /[^*]/.test(glob) ? glob : name
}

/** The configuration that reads one more artifact name beside the patterns in effect. */
export const globsText = (patterns: readonly string[], name: string): string =>
  [
    'tests:',
    '  artifact_globs:',
    ...[...patterns, globOf(name)].map((p) => `    - ${JSON.stringify(p)}`),
  ].join('\n')

const shardList = (shards: number[], total: number, what: string): string =>
  shards.length ? `${shards.length === 1 ? 'Shard' : 'Shards'} ${shards.join(', ')} of ${total} ${what}` : ''

/** The shards the totals lack, or null when every one reported; in a matrix of browsers a shard can report from some machines and not from others. */
export const missingText = (shards: Shards | null): string | null => {
  if (!shards?.missing.length) return null
  const { total, missing, reported } = shards
  const none = missing.filter((n) => !reported.includes(n))
  const some = missing.filter((n) => reported.includes(n))
  const said = [
    shardList(none, total, 'left no report'),
    shardList(some, total, 'left a report on some machines only'),
  ]
  return `${said.filter(Boolean).join('. ')}, so the totals are partial.`
}

/** The part of a run a timeline draws: where it starts, in milliseconds from the first attempt of any tool, and how long it is. */
export type Axis = { from: number; total: number }

const extent = (lanes: readonly Lane[]): Axis => {
  const spans = lanes.flatMap((l) => l.spans)
  const from = spans.reduce((at, s) => Math.min(at, s.offset_ms), spans[0]?.offset_ms ?? 0)
  const to = spans.reduce((at, s) => Math.max(at, s.offset_ms + s.duration_ms), from)
  return { from, total: to - from }
}

/** The lanes of one tool, on an axis from its first bar to its last when the run has another tool beside it. */
export const lanesOf = (
  timeline: Pick<E2ETimeline, 'lanes' | 'duration_ms'>,
  framework: Framework,
): { lanes: Lane[]; axis: Axis } => {
  const lanes = timeline.lanes.filter((l) => l.framework === framework)
  if (lanes.length === timeline.lanes.length) return { lanes, axis: { from: 0, total: timeline.duration_ms } }
  return { lanes, axis: extent(lanes) }
}

/** One machine of a run: the lanes of its workers, drawn from its first start to its last end. */
export type Machine = { id: string; name: string; lanes: Lane[]; up: Axis }

/** The machines of one tool in the order of their lanes; one without a shard number, or that shares it with another browser, is told by its report. */
export const machinesOf = (lanes: readonly Lane[]): Machine[] => {
  const groups = new Map<string, [Lane, ...Lane[]]>()
  for (const l of lanes) {
    const id = `${l.shard}|${l.machine}`
    const group = groups.get(id)
    if (group) group.push(l)
    else groups.set(id, [l])
  }
  const heads = [...groups.values()].map(([head]) => head)
  return [...groups].map(([id, group]) => {
    const [{ shard, machine, label }] = group
    const shared = heads.filter((h) => h.shard === shard).length > 1
    const name = shard === 0 ? machine || label : shared ? `Shard ${shard}, ${machine}` : `Shard ${shard}`
    return { id, name, lanes: group, up: extent(group) }
  })
}

/** The name of one lane: its machine, with the worker slot when the machine ran several at once. */
export const laneName = (m: Machine, lane: Lane): string => {
  if (m.lanes.length < 2) return m.name
  return lane.parallel === null
    ? `${m.name}, lane ${m.lanes.indexOf(lane) + 1}`
    : `${m.name}, worker slot ${lane.parallel}`
}

/** The time a lane had nothing to run while its machine was up; the wait before the machine starts is not idle time. */
export const idleMs = (lane: Lane, up: Axis): number => Math.max(0, up.total - lane.busy_ms)

/** The head of the timeline: its length and, when every machine reported, the longest one beside an even split of the same work. */
export const workText = (axis: Axis, machines: readonly Machine[], shards: Shards | null): string => {
  const all = `${ms(axis.total)} in all`
  if (machines.length < 2 || shards?.missing.length) return all
  const times = machines.map((m) => m.up.total)
  const even = times.reduce((sum, t) => sum + t, 0) / times.length
  return `${all}, longest machine ${ms(Math.max(...times))}, even split ${ms(even)}`
}

export const spanKey = (s: Span): string => `${s.test}|${s.spec}|${s.project}|${s.retry}|${s.offset_ms}`

/** The rank of the slowest spans of a run, from 1, by span key. */
export const slowest = (lanes: readonly Lane[], top = 3): Map<string, number> =>
  new Map(
    lanes
      .flatMap((l) => l.spans)
      .toSorted((a, b) => b.duration_ms - a.duration_ms)
      .slice(0, top)
      .map((s, i) => [spanKey(s), i + 1]),
  )

/** Orders the values of a filter with their most used first and drops the empty one. */
export const facet = (values: readonly string[]): string[] => {
  const seen = new Map<string, number>()
  for (const v of values) if (v) seen.set(v, (seen.get(v) ?? 0) + 1)
  return [...seen].toSorted((a, b) => b[1] - a[1] || a[0].localeCompare(b[0])).map(([v]) => v)
}
