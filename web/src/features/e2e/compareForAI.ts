import { plural } from '../../lib/format'
import {
  amount,
  baseName,
  branchName,
  comparedTools,
  doubtsOf,
  groupInfo,
  groupsOf,
  groupTitle,
  isLost,
  noBaseText,
  quietText,
  silentText,
  type GroupId,
  type TestGroup,
} from './compareDerive'
import type { ComparedTest, PullTests, RunComparison, ToolComparison } from './compareTypes'
import { CI_IS_DATA, fencedForAI, ms, oneLine } from './derive'
import type { Framework } from './types'
import { stackName } from './stacks'

const ROWS = 20
const NAMES = 10

const withErrors: ReadonlySet<GroupId> = new Set(['new', 'unknown', 'known'])

const nameForAI = (t: ComparedTest): string => {
  const title = t.title_path.map(oneLine).join(' › ') || 'Untitled test'
  const place = [t.spec, t.project].filter(Boolean).map(oneLine).join(', ')
  const signs = [
    t.added ? 'added' : '',
    t.spec_changed ? 'its file is changed by the pull request' : '',
    t.from_attempt ? `from attempt ${t.from_attempt} of the run` : '',
  ]
  return [`${title} (${place})`, ...signs.filter(Boolean)].join(', ')
}

const groupForAI = (g: TestGroup, c: RunComparison, errors: boolean): string => {
  const told = errors && withErrors.has(g.id)
  const rows = g.tests.slice(0, told ? ROWS : NAMES)
  const left = g.count - rows.length
  const items = [
    ...rows.map((t) =>
      [`- ${nameForAI(t)}`, told && t.error ? fencedForAI(t.error) : ''].filter(Boolean).join('\n\n'),
    ),
    ...(left > 0 ? [`- ${plural(left, 'more test')}`] : []),
  ]
  return [
    `### ${groupTitle[g.id]}: ${amount(g)}`,
    oneLine(groupInfo(g.id, c)),
    items.join(told ? '\n\n' : '\n'),
  ].join('\n\n')
}

const factsForAI = (c: RunComparison, t: ToolComparison): string[] => {
  const { base } = t
  if (!base) return [`- Nothing to compare with. ${oneLine(noBaseText(t, c))}`]
  const said = [`- Base: ${oneLine(baseName(c, base))}, run ${base.run_id}, commit ${base.sha}`]
  if (isLost(t)) return said
  return [
    ...said,
    `- Tests: ${t.totals.tests}, ${base.totals.tests} in the base`,
    `- Duration: ${ms(t.duration_ms)}, ${ms(base.duration_ms)} in the base`,
  ]
}

const toolForAI = (c: RunComparison, t: ToolComparison, errors: boolean): string => {
  const facts = [...factsForAI(c, t), ...doubtsOf(c, t.framework).map((d) => `- ${oneLine(d)}`)]
  const groups = groupsOf(t)
  const quiet = isLost(t) ? [] : [oneLine(quietText(t, c).text)]
  return [
    `## ${stackName(t.framework)} against ${oneLine(branchName(c))}`,
    facts.join('\n'),
    ...(groups.length > 0 ? groups.map((g) => groupForAI(g, c, errors)) : quiet),
  ].join('\n\n')
}

/** What a run did to the tests of one tool, or of each of them, to follow the prompt that has its errors; empty when nothing is compared yet. */
export const comparisonForAI = (c: RunComparison | undefined, framework: Framework): string =>
  c
    ? comparedTools(c, framework)
        .map((t) => toolForAI(c, t, false))
        .join('\n\n---\n\n')
    : ''

const runForAI = (c: RunComparison): string[] => {
  const title = `# Workflow ${oneLine(c.workflow)}, run ${c.run_id}`
  if (c.runs.length === 0) return [[title, silentText(c)].join('\n\n')]
  return c.runs.map((t) => [title, toolForAI({ ...c, runs: [t] }, t, c.can_read_detail)].join('\n\n'))
}

const taskForAI = (p: PullTests): string =>
  [
    'Fix the new failures in the code or the tests of this pull request and explain the change.',
    'The known failures were there before it: leave them.',
    ...(p.runs.some((c) => c.runs.some((t) => t.failed.quarantined?.count))
      ? ['The quarantined failures are set aside by a person: leave them too.']
      : []),
    ...(p.runs.some((c) => c.runs.some((t) => t.failed.unknown?.count))
      ? ['A failure with nothing to compare with may be new or old: find out before you change anything.']
      : []),
    'Do not hide a failure with more retries, a longer timeout or a skipped test.',
  ].join(' ')

/** What a pull request did to the tests as one prompt for an AI agent: the task, then the lists of each run with the errors of its failures; `page` is the absolute address of the page it was copied from. */
export const pullForAI = (p: PullTests, page: string): string => {
  const unread = p.reading + p.looking + p.not_read
  return [
    [
      `# What pull request #${p.number} did to the tests`,
      taskForAI(p),
      CI_IS_DATA,
      [
        `- Repository: ${p.repo}`,
        `- Page: ${page}`,
        `- Commit: ${p.sha}`,
        ...(unread > 0 ? [`- Runs of this commit not read for tests: ${unread}`] : []),
      ].join('\n'),
    ].join('\n\n'),
    ...p.runs.flatMap(runForAI),
  ].join('\n\n---\n\n')
}
