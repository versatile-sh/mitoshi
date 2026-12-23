import type { TestFilter } from '../../app/route'
import { count, plural } from '../../lib/format'
import { own } from '../../lib/own'
import type { Tone } from '../../ui'
import type { CompareBase, ComparedTest, RunComparison, TestDelta, ToolComparison } from './compareTypes'
import { matches, notesFor } from './derive'
import type { CoverageNote, E2EReport, E2ETest, Framework } from './types'
import { ALL_TOOLS, listText, stackName } from './stacks'

export const groupIds = [
  'new',
  'unknown',
  'flaky_new',
  'known',
  'quarantined',
  'fixed',
  'flaky_known',
  'flaky_unknown',
  'flaky_gone',
  'added',
  'removed',
  'changed',
] as const
/** The lists of a comparison in the order a reviewer asks for them: what broke first, then what was broken before, then what is better. */
export type GroupId = (typeof groupIds)[number]

export const groupTitle: Record<GroupId, string> = {
  new: 'New failures',
  unknown: 'Failures with nothing to compare with',
  flaky_new: 'Newly flaky',
  known: 'Known failures',
  quarantined: 'Quarantined failures',
  fixed: 'Fixed',
  flaky_known: 'Flaky before too',
  flaky_unknown: 'Flaky with nothing to compare with',
  flaky_gone: 'No longer flaky',
  added: 'Added',
  removed: 'Removed',
  changed: 'In changed files',
}

const info: Record<GroupId, (branch: string) => string> = {
  new: (b) => `Failed here. The newest earlier result on ${b} passed.`,
  unknown: (b) => `Failed here. The newest runs of ${b} have no result of them.`,
  flaky_new: (b) => `Needed a retry here and none on ${b}.`,
  known: (b) => `Already failed on ${b}.`,
  quarantined: () => 'Failed here and count for nothing: somebody set them aside.',
  fixed: (b) => `Failed on ${b} and passed here.`,
  flaky_known: (b) => `Needed a retry on ${b} and here.`,
  flaky_unknown: (b) => `Needed a retry here. No result on ${b} can tell if they did before.`,
  flaky_gone: (b) => `Needed a retry on ${b} and none here, which says nothing about the next run.`,
  added: (b) => `Not on ${b}. A test with a new name counts as one added and one removed.`,
  removed: (b) => `Only on ${b}: deleted, renamed, or left out by a filter.`,
  changed: () => 'Every test of a file that the pull request changes.',
}

/** The branch a run is compared with, in words also when nobody knows its name. */
export const branchName = (c: Pick<RunComparison, 'base_branch'>): string =>
  c.base_branch || 'the base branch'

/** What the tests of a group have in common. */
export const groupInfo = (id: GroupId, c: Pick<RunComparison, 'base_branch'>): string =>
  info[id](branchName(c))

/** The branch that the tests of a tool were compared with; empty when the tool has no base there. */
export const baseOf = (c: Pick<RunComparison, 'base_branch' | 'runs'>, framework: Framework): string =>
  c.runs.some((t) => t.framework === framework && t.base) ? c.base_branch : ''

/** The base run by name, `main #1116`, or the branch alone when the number is not known. */
export const baseName = (c: Pick<RunComparison, 'base_branch'>, base: CompareBase): string =>
  base.run_number > 0 ? `${branchName(c)} #${base.run_number}` : branchName(c)

/** The comparison of one tool, or undefined when the run has no result of it. */
export const compared = (c: RunComparison | undefined, framework: Framework): ToolComparison | undefined =>
  c?.runs.find((t) => t.framework === framework)

/** The tools of a comparison that a source of the tests stands for: one, or every tool that left a report. */
export const comparedTools = (c: RunComparison | undefined, framework: Framework): ToolComparison[] =>
  (c?.runs ?? []).filter((t) => (framework === ALL_TOOLS ? !isLost(t) : t.framework === framework))

/** The name of the base for the head of a panel; empty while it is not known. */
export const comparedWith = (c: RunComparison | undefined, framework: Framework): string => {
  if (!c) return ''
  const names = new Set(comparedTools(c, framework).map((t) => (t.base ? baseName(c, t.base) : 'no base')))
  return names.size > 1 ? 'several bases' : [...names].join('')
}

const listOf = (c: ToolComparison): Record<GroupId, TestDelta | null> => ({
  new: c.failed.new,
  unknown: c.failed.unknown,
  flaky_new: c.flaky.new,
  known: c.failed.known,
  quarantined: c.failed.quarantined ?? null,
  fixed: c.failed.fixed,
  flaky_known: c.flaky.known,
  flaky_unknown: c.flaky.unknown,
  flaky_gone: c.flaky.gone,
  added: c.added,
  removed: c.removed,
  changed: c.changed,
})

export type TestGroup = TestDelta & { id: GroupId }

const listsOf = (tools: readonly ToolComparison[]): TestGroup[] => {
  const lists = tools.map(listOf)
  return groupIds.flatMap((id) => {
    const full = lists.flatMap((l) => (l[id]?.count ? [l[id]] : []))
    if (full.length === 0) return []
    return [
      {
        id,
        count: full.reduce((n, l) => n + l.count, 0),
        partial: full.some((l) => l.partial),
        tests: full.flatMap((l) => l.tests),
      },
    ]
  })
}

/** The lists of a comparison that hold a test, in their order; of several tools each list has the tests of all. */
export const groupsOf = (...tools: readonly ToolComparison[]): TestGroup[] => listsOf(tools)

/** A count, or the least it can be when a report lacks tests. */
export const amount = (list: Pick<TestDelta, 'count' | 'partial'>): string =>
  list.partial ? `at least ${count(list.count)}` : count(list.count)

/** The rows of a group that pass the filters; a test of the base alone has no result and no tags here, so a filter on those leaves it out. */
export const keptRows = (
  rows: readonly ComparedTest[],
  f: TestFilter,
  here: ReadonlyMap<string, E2ETest>,
): ComparedTest[] =>
  rows.filter((row) => {
    const test = here.get(row.id)
    if (test) return matches(test, f)
    if (f.outcome?.length || f.tag?.length) return false
    return matches({ ...row, outcome: 'passed', tags: [] }, f)
  })

const gapText: Record<string, string> = {
  still_running: 'it is still going',
  stopped: 'a job was stopped before it was done',
  global_errors: 'an error happened outside of any test',
  missing_project: 'a project that the base has left no result, and a job failed',
  missing_shard: 'a shard left no report',
  failed: 'an artifact could not be read',
  expired: 'an artifact has expired',
  too_large: 'an artifact is too large to read',
  too_many_artifacts: 'it has more artifacts than are read',
  too_many_entries: 'an artifact holds too many files',
  truncated: 'a list was cut',
  unknown_format: 'a report has a format that is not known',
  unknown_version: 'a report comes from a version that is not known',
  only_failures: 'a report lists failures only',
  ran_again: 'a job ran again and left no new report',
  maybe_ran_again: 'it is not known if a job ran again, so a result may be old',
  never_started: 'a shard stopped before it started every file',
}

const shardText = (notes: readonly CoverageNote[], framework: Framework): string => {
  const shards = notesFor(notes, framework).flatMap((n) =>
    n.reason === 'missing_shard' && n.shard > 0 ? [n.shard] : [],
  )
  if (shards.length === 0) return 'a shard left no report'
  return `${shards.length === 1 ? 'shard' : 'shards'} ${shards.join(', ')} left no report`
}

const gapsText = (gaps: readonly string[], notes: readonly CoverageNote[], framework: Framework): string =>
  gaps
    .map((g) =>
      g === 'missing_shard'
        ? shardText(notes, framework)
        : (own(gapText, g) ?? 'a part of the report is missing'),
    )
    .join(', ')

/** What to say of a run without any test report, although its workflow is known to have tests. */
export const silentText = (c: Pick<RunComparison, 'running'>): string =>
  c.running
    ? 'This run is still going and has no test report yet.'
    : 'This run failed and left no test report. Earlier runs of this workflow have one.'

const LOST = 'no_report'

/** Whether the base has tests of a tool that left nothing in this run although a job failed. */
export const isLost = (t: ToolComparison): boolean => t.gaps.includes(LOST)

/** Whether both reports have every test, so that an empty list means that there is none. */
export const isWhole = (t: ToolComparison): boolean =>
  t.gaps.length === 0 && t.base !== null && t.base.gaps.length === 0

const nameOf = (t: ToolComparison): string => stackName(t.framework)

/** What to say of a comparison whose lists are all empty; it claims no more than the two reports can prove. */
export const quietText = (
  tools: ToolComparison | readonly ToolComparison[],
  c: Pick<RunComparison, 'base_branch'>,
): { title: string; text: string } => {
  const all = [tools].flat()
  const blind = all.filter((t) => t.totals.flaky === null).map(nameOf)
  const whose = blind.length === all.length ? '' : ` for ${listText(blind)}`
  const retries = blind.length > 0 ? ` Whether a retry was needed is not available${whose}.` : ''
  const failed = blind.length === all.length ? 'No test failed' : 'No test failed or needed a retry'
  if (all.every(isWhole))
    return {
      title: 'No difference',
      text: `${failed}, and none was fixed, added or removed since ${branchName(c)}.${retries}`,
    }
  if (all.some((t) => t.base))
    return { title: 'No difference found', text: `${failed} in the results that were read.${retries}` }
  return { title: 'Nothing failed', text: `${failed}.${retries}` }
}

/** Why one tool has no base, in a sentence. */
export const noBaseText = (t: ToolComparison, c: Pick<RunComparison, 'base_branch'>): string => {
  if (!c.base_branch) return 'The base branch is not known.'
  switch (t.no_base) {
    case 'no_run':
      return `${c.base_branch} has no earlier run of this workflow.`
    case 'no_report':
      return `No report of ${stackName(t.framework)} in ${plural(t.looked, 'earlier run')} of this workflow on ${c.base_branch}.`
    case 'unread':
      return `The reports of the earlier runs on ${c.base_branch} could not be read.`
    case 'other_format':
      return `The reports on ${c.base_branch} have another format, which names the tests in another way.`
    default:
      return `The earlier runs on ${c.base_branch} could not be listed.`
  }
}

/** Where the sentences are read: the page of the run names its missing parts already, any other place has to. */
export type Place = 'run' | 'elsewhere'

const hereText = (t: ToolComparison, c: RunComparison, place: Place): string => {
  if (t.gaps.length === 0) return ''
  if (t.gaps.every((g) => g === 'still_running'))
    return 'This run is still going: more tests may fail, and the tests that are gone are not known before it is over.'
  if (place === 'run')
    return 'This run may lack tests, so every list may be longer and the tests that are gone are not known.'
  return `This run may lack tests: ${gapsText(t.gaps, c.coverage, t.framework)}. Every list may be longer, and the tests that are gone are not known.`
}

const thereText = (t: ToolComparison, c: RunComparison): string =>
  t.base && t.base.gaps.length > 0
    ? `${baseName(c, t.base)} may lack tests: ${gapsText(t.base.gaps, [], t.framework)}. More tests may be fixed, and the tests that were added are not known.`
    : ''

const flakyText = (t: ToolComparison, c: RunComparison): string => {
  if (!t.base || (t.totals.flaky !== null && t.base.totals.flaky !== null)) return ''
  return `The report of ${t.totals.flaky === null ? 'this run' : baseName(c, t.base)} does not tell retries, so flaky tests cannot be compared.`
}

const filesText = (t: ToolComparison, c: RunComparison): string => {
  if (c.pull_request === 0) return ''
  if (t.changed === null) return `The files that pull request #${c.pull_request} changes could not be read.`
  return t.changed.partial && t.gaps.length === 0
    ? `Pull request #${c.pull_request} changes more files than are read, so more tests may be in changed files.`
    : ''
}

const lostText = (t: ToolComparison, c: RunComparison): string =>
  t.base
    ? `${stackName(t.framework)} left no report in this run, and a job failed. ${baseName(c, t.base)} has ${plural(t.base.totals.tests, 'test')} of it.`
    : ''

/** Why the rows of a run have no error text, for a reader who may not see it; empty when nothing is held back. */
export const closedText = (c: RunComparison, t: ToolComparison): string =>
  !c.can_read_detail && t.totals.failed > 0 ? 'The text of errors needs the export permission.' : ''

/** What keeps a comparison from being whole, one sentence each: what this run lacks first, then the base, then a tool that left nothing. Of several tools a sentence that is not true of all names the ones it is about. */
export const doubtsOf = (c: RunComparison, framework: Framework, place: Place = 'elsewhere'): string[] => {
  const tools = comparedTools(c, framework).filter((t) => !isLost(t))
  const said = [hereText, thereText, flakyText, filesText].flatMap((about) => {
    const texts = tools.map((t) => about(t, c, place))
    return [...new Set(texts)].filter(Boolean).map((text) => {
      const whose = tools.filter((_, i) => texts[i] === text)
      return whose.length === tools.length ? text : `${listText(whose.map(nameOf))}: ${text}`
    })
  })
  return [...said, ...c.runs.filter(isLost).map((t) => lostText(t, c))].filter(Boolean)
}

/** One count of a comparison in words; `partial` means that there may be more. */
export type Tally = { id: GroupId; tone: Tone; text: string; partial: boolean }

const tallies: { id: GroupId; tone: Tone; text: (n: number) => string }[] = [
  { id: 'new', tone: 'danger', text: (n) => plural(n, 'new failure') },
  { id: 'unknown', tone: 'danger', text: (n) => `${plural(n, 'failure')} with nothing to compare with` },
  { id: 'flaky_new', tone: 'warn', text: (n) => `${n} newly flaky` },
  { id: 'known', tone: 'neutral', text: (n) => plural(n, 'known failure') },
  { id: 'quarantined', tone: 'neutral', text: (n) => `${n} quarantined` },
  { id: 'fixed', tone: 'ok', text: (n) => `${n} fixed` },
]

/** The counts that decide a review, in words; a count of zero is left out. */
export const tallyOf = (...tools: readonly ToolComparison[]): Tally[] => {
  const lists = groupsOf(...tools)
  return tallies.flatMap(({ id, tone, text }) => {
    const list = lists.find((l) => l.id === id)
    return list ? [{ id, tone, text: text(list.count), partial: list.partial }] : []
  })
}

const sameMarks = (report: E2EReport, c: RunComparison): boolean =>
  c.runs.every((t) => {
    const mark = new Map(
      report.runs.find((r) => r.framework === t.framework)?.tests.map((x) => [x.id, x.failure]),
    )
    return [t.failed.new, t.failed.known, t.failed.unknown].every(
      (list) => list?.tests.every((x) => (mark.get(x.id) ?? x.failure) === x.failure) ?? true,
    )
  })

/** Whether a report was judged before the base of the run was read, so its marks say less than the comparison. */
export const isOutdated = (report: E2EReport | undefined, c: RunComparison): boolean =>
  report !== undefined && !sameMarks(report, c)
