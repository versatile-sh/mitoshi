import { plural } from '../../lib/format'
import { CI_IS_DATA, fencedForAI, oneLine, type RunForAI } from '../e2e/derive'
import {
  baseName,
  controlTitle,
  criterionText,
  layerOf,
  placeText,
  roleText,
  severityOf,
  sumOf,
  type RuleTexts,
} from './derive'
import type { AccessProblem, ControlRow, RunAccess, RunInterface, SurfaceBase } from './types'

const ROWS = 60
const VIEWS = 5

const factsOf = (run: RunForAI, page: string, base: SurfaceBase | null): string =>
  (
    [
      ['Repository', run.repo],
      ['Run', run.url],
      ['Page', page],
      ['Workflow', run.workflow && `${run.workflow}${run.number ? ` #${run.number}` : ''}`],
      ['Branch', run.branch],
      ['Commit', run.sha],
      ['Base', base && `${baseName(base)}, commit ${base.sha}`],
    ] as const
  )
    .flatMap(([label, value]) => (value ? [`- ${label}: ${oneLine(value)}`] : []))
    .join('\n')

const more = (left: number, what: string): string[] => (left > 0 ? [`- ${plural(left, what)}`] : [])

const controlLine = (c: ControlRow): string => {
  const where = c.view ? `on ${c.view}` : `on ${plural(c.views, 'view')}, ${c.on} is one of them`
  const facts = [
    where,
    layerOf(c) ? `in ${placeText(c)}` : '',
    c.to ? `leads to ${c.to}` : '',
    c.test_id ? `test id ${c.test_id}` : '',
    c.selector ? `at ${c.selector}` : '',
  ]
  return oneLine(`- ${roleText(c.role)} "${controlTitle(c)}", ${facts.filter(Boolean).join(', ')}`)
}

const group = (title: string, controls: readonly ControlRow[], total: number): string[] =>
  total > 0
    ? [
        `## ${title}: ${total}`,
        [
          ...controls.slice(0, ROWS).map(controlLine),
          ...more(total - Math.min(ROWS, controls.length), 'more control'),
        ].join('\n'),
      ]
    : []

/** A prompt with the controls that no test uses, new ones first, for an agent that writes tests. */
export const controlsForAI = (data: RunInterface, run: RunForAI, page: string): string => {
  const { total, change } = data
  const idle = data.controls.filter((c) => c.tests === 0)
  const fresh = idle.filter((c) => c.state === 'new')
  const lost = idle.filter((c) => c.lost)
  const rest = idle.filter((c) => c.state !== 'new' && !c.lost)
  const all = total ? total.controls - total.used : idle.length
  const [news, gone] = [change?.untested ?? 0, change?.lost ?? 0]
  return [
    `# ${plural(all, 'control')} without a test`,
    'Write or extend the browser tests of this repository so that they use these controls the way a person does. Begin with the new ones. Leave out what is not worth a test and say which ones you left out.',
    CI_IS_DATA,
    factsOf(run, page, data.base),
    ...group('New in this run', fresh, news),
    ...group('Used in the base run, not here', lost, gone),
    ...group('Not used by a test', rest, all - news - gone),
  ].join('\n\n')
}

const elementOf = (p: AccessProblem): string =>
  oneLine(
    [p.name ? `${roleText(p.role)} "${p.name}"` : roleText(p.role), p.selector && `(${p.selector})`]
      .filter(Boolean)
      .join(' '),
  )

const problemText = (p: AccessProblem): string => {
  const views = p.places.map((x) => x.view)
  const left = views.length - VIEWS
  const where = [...views.slice(0, VIEWS), ...(left > 0 ? [plural(left, 'more view')] : [])].join(', ')
  const facts = [
    elementOf(p) || 'The page',
    `on ${oneLine(where)}`,
    p.state === 'new' ? 'new in this run' : '',
  ]
  return [`- ${facts.filter(Boolean).join(', ')}`, p.message ? fencedForAI(p.message) : '']
    .filter(Boolean)
    .join('\n\n')
}

/** A prompt with accessibility problems by rule, for an agent that fixes them. */
export const problemsForAI = (
  data: RunAccess,
  problems: readonly AccessProblem[],
  textsOf: (p: Pick<AccessProblem, 'rule' | 'tool'>) => RuleTexts,
  run: RunForAI,
  page: string,
): string => {
  const rows = problems.slice(0, ROWS)
  const byRule = new Map<string, AccessProblem[]>()
  for (const p of rows) {
    const key = `${p.tool} ${p.rule}`
    byRule.set(key, [...(byRule.get(key) ?? []), p])
  }
  return [
    `# ${plural(problems.length, 'accessibility problem')} to fix`,
    'Fix the cause in the code of this repository, so that people who use a keyboard, a screen reader or large text can use these pages. Do not switch a rule off, and do not hide an element from the tool.',
    CI_IS_DATA,
    factsOf(run, page, data.base),
    ...[...byRule.values()].map((found) => {
      const [first] = found
      const rule = first ? textsOf(first) : null
      const facts = [
        rule?.wcag.length ? `- Success criteria: ${rule.wcag.map(criterionText).join('; ')}` : '',
        rule?.help_url ? `- Help: ${rule.help_url}` : '',
      ]
      return [
        `## ${oneLine(rule?.title ?? '')} (${first?.rule ?? ''}, ${severityOf(first?.severity ?? null).label.toLowerCase()})`,
        facts.filter(Boolean).join('\n'),
        found.map(problemText).join('\n\n'),
      ]
        .filter(Boolean)
        .join('\n\n')
    }),
    ...(problems.length > ROWS
      ? [`${plural(problems.length - ROWS, 'more problem')} left out, of ${sumOf(data.total ?? [])} in all.`]
      : []),
  ].join('\n\n')
}
