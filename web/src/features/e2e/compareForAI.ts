import { plural } from '../../lib/format'
import {
  amount,
  baseName,
  branchName,
  compared,
  doubtsOf,
  groupInfo,
  groupsOf,
  groupTitle,
  noBaseText,
  type GroupId,
  type TestGroup,
} from './compareDerive'
import type { ComparedTest, PullTests, RunComparison, ToolComparison } from './compareTypes'
import { CI_IS_DATA, fencedForAI, frameworkLabel, ms, oneLine } from './derive'
import type { Framework } from './types'

const ROWS = 20
const NAMES = 10

const withErrors: ReadonlySet<GroupId> = new Set(['new', 'unknown', 'known'])

const nameForAI = (t: ComparedTest): string => {
  const title = t.title_path.map(oneLine).join(' › ') || 'Untitled test'
  const place = [t.spec, t.project].filter(Boolean).map(oneLine).join(', ')
  const signs = [t.added ? 'added' : '', t.spec_changed ? 'its spec file is changed by the pull request' : '']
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

const toolForAI = (c: RunComparison, t: ToolComparison, errors: boolean): string => {
  const { base } = t
  const facts = [
    base
      ? `- Base: ${oneLine(baseName(c, base))}, run ${base.run_id}, commit ${base.sha}`
      : `- Nothing to compare with. ${oneLine(noBaseText(t, c))}`,
    ...(base ? [`- Tests: ${t.totals.tests}, ${base.totals.tests} in the base`] : []),
    ...(base ? [`- Duration: ${ms(t.duration_ms)}, ${ms(base.duration_ms)} in the base`] : []),
    ...doubtsOf(c, t.framework).map((d) => `- ${oneLine(d)}`),
  ]
  const groups = groupsOf(t)
  return [
    `## ${frameworkLabel[t.framework]} against ${oneLine(branchName(c))}`,
    facts.join('\n'),
    ...(groups.length > 0
      ? groups.map((g) => groupForAI(g, c, errors))
      : ['No test failed, needed a retry, was fixed, added or removed.']),
  ].join('\n\n')
}

/** What a run did to the tests of one tool, to follow the prompt that has its errors; empty when nothing is compared yet. */
export const comparisonForAI = (c: RunComparison | undefined, framework: Framework): string => {
  const tool = compared(c, framework)
  return c && tool ? toolForAI(c, tool, false) : ''
}

/** What a pull request did to the browser tests as one prompt for an AI agent: the task, then the lists of each run with the errors of its failures; `page` is the absolute address of the page it was copied from. */
export const pullForAI = (p: PullTests, page: string): string =>
  [
    [
      `# What pull request #${p.number} did to the browser tests`,
      'Fix the new failures in the code or the tests of this pull request and explain the change. The known failures were there before it: leave them. Do not hide a failure with more retries, a longer timeout or a skipped test.',
      CI_IS_DATA,
      [`- Repository: ${p.repo}`, `- Page: ${page}`, `- Commit: ${p.sha}`].join('\n'),
    ].join('\n\n'),
    ...p.runs.flatMap((c) =>
      c.runs.map((t) =>
        [`# Workflow ${oneLine(c.workflow)}, run ${c.run_id}`, toolForAI(c, t, c.can_read_detail)].join(
          '\n\n',
        ),
      ),
    ),
  ].join('\n\n---\n\n')
