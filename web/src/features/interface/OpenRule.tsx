import { useMemo, useState } from 'react'
import { runHref } from '../../app/route'
import { count, plural } from '../../lib/format'
import { Cell, Empty, Stat, StatGrid } from '../../ui'
import { OpenHead } from '../e2e/OpenHead'
import { usePaged } from '../e2e/parts'
import { criterionText, elementText, severityOf, viewTitle } from './derive'
import { workflowName } from './fleet'
import { FromRun } from './FromRun'
import { useRunAccess, useRunInterface } from './interfaceApi'
import { ElementFacts, HowToFix, type MapOf } from './OpenProblem'
import { Fold, SeverityMark, StateMark, Unread } from './parts'
import { ACCESSIBILITY, INTERFACE } from './sources'
import type { AccessProblem, FleetRule, RunAccess } from './types'

const runOf = (r: FleetRule) => ({ repo: r.repo, id: r.run_id, attempt: r.run_attempt })

const isOf =
  (rule: FleetRule) =>
  (p: AccessProblem): boolean =>
    p.rule === rule.id && p.tool === rule.tool && !p.review

const whereText = ([first, ...others]: AccessProblem['places']): string =>
  first && others.length === 0 ? viewTitle(first.view) : plural(first ? others.length + 1 : 0, 'view')

const Figures = ({ rule: r }: { rule: FleetRule }) => (
  <div className="e2e-tiles">
    <StatGrid compact>
      <Stat
        id="rule-runs"
        title="Runs"
        info="In how many of the runs that checked pages the rule found something, over the time range."
        value={count(r.runs)}
        sub={`of ${plural(r.checked, 'run')} that checked pages`}
      />
      <Stat
        id="rule-problems"
        title="Problems now"
        info="How many elements of the newest run have the problem. An element that many views have counts once."
        value={count(r.problems)}
        tone={r.problems === 0 ? 'neutral' : severityOf(r.severity).tone === 'danger' ? 'danger' : 'warn'}
        sub={r.problems > 0 ? 'in the newest run' : 'gone from the newest run'}
      />
      <Stat
        id="rule-views"
        title="Views"
        info="On how many views of the newest run the rule found something."
        value={count(r.views)}
        sub="with the problem"
      />
    </StatGrid>
  </div>
)

type ElementsProps = { rule: FleetRule; data: RunAccess; mapOf: MapOf }

const Elements = ({ rule, data, mapOf }: ElementsProps) => {
  const [open, setOpen] = useState<string | null>(null)
  const problems = useMemo(() => data.problems.filter(isOf(rule)), [data, rule])
  const { shown, more } = usePaged(problems, 'Open the run to see all of them.')
  if (problems.length === 0)
    return <Empty title="No element is listed">The run says how many there are, but not which ones.</Empty>
  return (
    <>
      <ul className="ui-folds">
        {shown.map((p) => (
          <Fold
            key={p.id}
            open={p.id === open}
            onToggle={() => setOpen(p.id === open ? null : p.id)}
            head={
              <>
                <span className="ui-fold-name">
                  <span className="clip">{elementText(p)}</span>
                </span>
                <StateMark state={p.state} />
                <span className="ui-fold-end ln-quiet">{whereText(p.places)}</span>
              </>
            }
          >
            <ElementFacts problem={p} canRead={data.can_read_detail} mapOf={mapOf} />
          </Fold>
        ))}
      </ul>
      {more}
    </>
  )
}

type OpenRuleProps = { rule: FleetRule; onClose?: (() => void) | undefined }

/** One accessibility rule beside the list it is in: how often it comes back, how to fix it and the elements of the newest run that have the problem, each of which opens in place. */
export const OpenRule = ({ rule: r, onClose }: OpenRuleProps) => {
  const run = runOf(r)
  const asked = useRunAccess(run)
  const views = useRunInterface(run).currentData?.views
  const mapped = useMemo(() => new Set((views ?? []).map((v) => v.view)), [views])
  const criteria = r.wcag.map(criterionText).join(', ')
  const mapOf: MapOf = (view, control) =>
    mapped.has(view)
      ? runHref(run, {
          tab: 'tests',
          tests: { tool: INTERFACE, page: view, ...(control ? { control } : {}) },
        })
      : null
  return (
    <div className="e2e-one">
      <OpenHead
        name={<h2 className="e2e-title">{r.title}</h2>}
        marks={<SeverityMark severity={r.severity} />}
        place={[workflowName(r, true), [r.id, r.tool].filter(Boolean).join(', '), criteria]
          .filter(Boolean)
          .join(' · ')}
        closeLabel="Close the rule"
        onClose={onClose}
      >
        <FromRun
          of={r}
          says={r.problems > 0 ? 'Found in the newest run,' : 'Last found in'}
          tests={{ tool: ACCESSIBILITY, rule: [r.id] }}
        >
          <HowToFix href={r.help_url} />
        </FromRun>
      </OpenHead>
      <div className="e2e-one-body">
        <Figures rule={r} />
        <Cell id="interface-rule-elements" size="grow" body="list" title="Elements with the problem">
          {asked.currentData ? (
            <Elements rule={r} data={asked.currentData} mapOf={mapOf} />
          ) : (
            <Unread asked={asked} />
          )}
        </Cell>
      </div>
    </div>
  )
}
