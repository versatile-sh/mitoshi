import { useState } from 'react'
import { plural } from '../../lib/format'
import { Button, Table, Th } from '../../ui'
import { ListRow } from '../e2e/ListRow'
import { RowTip, usePaged } from '../e2e/parts'
import { byRule, criteriaOf, elementText, type RuleGroup, type RuleTexts } from './derive'
import { SeverityMark, StateMark, tipOf, ViewName } from './parts'
import type { AccessProblem } from './types'

/** Finds the texts of the rule of a problem. */
export type TextsOf = (p: Pick<AccessProblem, 'rule' | 'tool'>) => RuleTexts

const FIRST = 8

const Where = ({ places }: Pick<AccessProblem, 'places'>) => {
  const [first] = places
  return places.length === 1 && first ? <ViewName view={first.view} /> : plural(places.length, 'view')
}

type RowProps = { problem: AccessProblem; group: RuleGroup; open: boolean; to: string }

const Row = ({ problem: p, group, open, to }: RowProps) => {
  const rated = group.severity === null && p.severity !== null
  const told = group.state === null && p.state !== null
  return (
    <ListRow
      label="Element"
      name={elementText(p)}
      to={to}
      tip={tipOf(elementText(p), p.places.map((at) => at.view).join(', '))}
      current={open}
      marks={
        rated || told ? (
          <>
            {rated ? <SeverityMark severity={p.severity} /> : null}
            {told ? <StateMark state={p.state} /> : null}
          </>
        ) : undefined
      }
      place={<Where places={p.places} />}
    />
  )
}

type GroupProps = {
  group: RuleGroup
  rule: RuleTexts
  few: boolean
  open: string | undefined
  to: (id: string) => string
}

const Group = ({ group, rule, few, open, to }: GroupProps) => {
  const [whole, setWhole] = useState(false)
  const [first] = group.problems
  const every = whole || !few || group.problems.length <= FIRST + 1
  const start = every ? group.problems : group.problems.slice(0, FIRST)
  const chosen = group.problems.find((p) => p.id === open)
  const shown = chosen && !start.includes(chosen) ? [...start, chosen] : start
  const left = group.problems.length - shown.length
  if (!first) return null
  return (
    <tbody className="e2e-cause-group">
      <tr className="dt-group">
        <td>
          <span className="e2e-cause">
            {group.severity === null ? null : <SeverityMark severity={group.severity} />}
            <RowTip
              tip={tipOf(rule.title, [first.rule, first.tool, criteriaOf(rule)].filter(Boolean).join(', '))}
            >
              {(bind) => (
                <span className="clip ui-rule" tabIndex={0} {...bind}>
                  {rule.title}
                </span>
              )}
            </RowTip>
            <span className="e2e-signs">
              <StateMark state={group.state} />
              <span className="muted mono">{group.problems.length}</span>
            </span>
          </span>
        </td>
      </tr>
      {shown.map((p) => (
        <Row key={p.id} problem={p} group={group} open={p.id === open} to={to(p.id)} />
      ))}
      {left > 0 ? (
        <tr className="ui-rest">
          <td>
            <Button variant="ghost" onClick={() => setWhole(true)}>
              Show {left} more of this rule
            </Button>
          </td>
        </tr>
      ) : null}
    </tbody>
  )
}

type ProblemListProps = {
  problems: readonly AccessProblem[]
  rest: string
  textsOf: TextsOf
  open: string | undefined
  to: (id: string) => string
}

/** Accessibility problems under the rule that found them, the new and the worst first; a row is one element and opens beside the list. */
export const ProblemList = ({ problems, rest, textsOf, open, to }: ProblemListProps) => {
  const { shown, more } = usePaged(problems, rest)
  const groups = byRule(shown)
  return (
    <>
      <Table className="ln-table e2e-table" label="Accessibility problems by rule">
        <thead className="visually-hidden">
          <tr>
            <Th>Element</Th>
          </tr>
        </thead>
        {groups.map((g) => (
          <Group
            key={g.key}
            group={g}
            rule={g.problems[0] ? textsOf(g.problems[0]) : { title: g.key, wcag: [], help_url: '' }}
            few={groups.length > 1}
            open={open}
            to={to}
          />
        ))}
      </Table>
      {more}
    </>
  )
}
