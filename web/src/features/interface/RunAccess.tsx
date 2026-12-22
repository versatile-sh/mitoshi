import { Fragment, useEffect, useMemo } from 'react'
import { useRunQuery } from '../../api/api'
import type { TestsFocus } from '../../app/route'
import { plural } from '../../lib/format'
import { useRoomForLists } from '../../lib/media'
import { Cell, CopyButton, Empty, Icon, RouteLink, Segmented, Stat, StatGrid, Table, Td, Th } from '../../ui'
import { CsvButton } from '../e2e/csv'
import { facet } from '../e2e/derive'
import { RowName, usePaged } from '../e2e/parts'
import {
  baseName,
  criteriaOf,
  criterionText,
  doubtsOf,
  elementText,
  matchesProblem,
  matchesRule,
  noBaseText,
  ruleTexts,
  severitiesIn,
  severityCounts,
  severityOf,
  stateOf,
  sumOf,
  type RuleTexts,
} from './derive'
import { problemsForAI } from './forAI'
import { paths, useRunAccess, useRunInterface } from './interfaceApi'
import {
  Doubts,
  FilterBar,
  Fold,
  isNarrowed,
  NoMatch,
  NothingLeft,
  SeverityMark,
  StateMark,
  Unanswered,
  ViewName,
  type Facet,
  type SurfaceProps,
} from './parts'
import { INTERFACE } from './sources'
import {
  changeStates,
  severities,
  type AccessProblem,
  type AccessRule,
  type RunAccess as Answer,
  type SeverityCount,
} from './types'

const lists = ['problems', 'rules', 'fixed', 'review'] as const
type List = (typeof lists)[number]

const listLabel: Record<List, string> = {
  problems: 'Problems',
  rules: 'Rules',
  fixed: 'Fixed',
  review: 'To review',
}

const listTitle: Record<List, string> = {
  problems: 'Accessibility problems',
  rules: 'Rules that found something',
  fixed: 'Fixed since the base run',
  review: 'For a person to judge',
}

const listInfo: Record<List, string> = {
  problems:
    'One rule about one element is one problem, however many views have the element. New ones are first, then the worst. New means that the base run checked the same view and did not find it.',
  rules: 'The rules that found something in this run, the worst first. Open one to see its problems.',
  fixed: 'Problems of the base run that are gone from views which this run checked too.',
  review:
    'Elements that the tool could not decide about, such as text over a picture. They are in no number of this page.',
}

const REST = 'Filter the list, or save all of it as CSV.'
const FEW_VIEWS = 20

type Known = Answer & { total: SeverityCount[] }
type TextsOf = (p: Pick<AccessProblem, 'rule' | 'tool'>) => RuleTexts

const checkedText = (data: Answer): string => {
  const failed = data.checks.reduce((n, c) => n + c.failed, 0)
  const tools = data.tools.map((t) => [t.name, t.version].filter(Boolean).join(' ')).join(', ')
  return [`by ${tools}`, failed > 0 ? `${plural(failed, 'check')} failed` : ''].filter(Boolean).join(', ')
}

const Figures = ({ data, link }: { data: Known; link: SurfaceProps['link'] }) => {
  const { base, change, total } = data
  const count = sumOf(total)
  const checked = new Set(data.checks.filter((c) => c.checks > c.failed).map((c) => c.view)).size
  const grave = total.some((s) => severityOf(s.severity).tone === 'danger')
  return (
    <div className="e2e-tiles">
      <StatGrid compact>
        <Stat
          id="access-new"
          title="New problems"
          info="Problems on views that the base run checked too, and where it did not find them. The base is the newest earlier run of the same workflow on the branch this change goes into, or on the default branch."
          {...(change === null || base === null
            ? { off: `Not available. ${noBaseText(data.no_base)}` }
            : {
                value: String(change.fresh),
                tone: change.fresh > 0 ? ('danger' as const) : ('neutral' as const),
                sub:
                  `against ${baseName(base)}` +
                  (change.unknown > 0 ? `; ${change.unknown} could not be compared` : ''),
                ...(change.fresh > 0
                  ? { drill: { to: link({ state: ['new'] }), label: 'List the new problems' } }
                  : {}),
              })}
        />
        <Stat
          id="access-problems"
          title="Problems"
          info="One rule about one element is one problem, however many views have the element. The severity is the word of the tool; no score is made of it."
          value={String(count)}
          tone={count === 0 ? 'neutral' : grave ? 'danger' : 'warn'}
          sub={count === 0 ? 'on the views that were checked' : severityCounts(total)}
        />
        <Stat
          id="access-fixed"
          title="Fixed"
          info="Problems of the base run that are gone from views which this run checked too."
          {...(change === null
            ? { off: 'Not available without a base run.' }
            : {
                value: String(change.fixed),
                sub: `${plural(change.known, 'known problem')} left`,
                ...(change.fixed > 0
                  ? { drill: { to: link({ list: 'fixed' }), label: 'List the fixed problems' } }
                  : {}),
              })}
        />
        <Stat
          id="access-views"
          title="Views checked"
          info="Views that an accessibility tool looked at in this run. A tool finds only a part of the problems: a view without one still needs a person with a keyboard and a screen reader."
          value={String(checked)}
          sub={checkedText(data)}
        />
      </StatGrid>
    </div>
  )
}

type DetailProps = {
  problem: AccessProblem
  rule: RuleTexts
  canRead: boolean
  mapOf: (view: string, control: string) => string | null
}

const Detail = ({ problem: p, rule, canRead, mapOf }: DetailProps) => {
  const shown = p.places.slice(0, FEW_VIEWS)
  const left = p.places.length - shown.length
  return (
    <>
      <div className="ui-block">
        {p.message ? (
          <p className="ui-said">{p.message}</p>
        ) : canRead ? null : (
          <p className="muted">What the tool said about this element needs the export permission.</p>
        )}
        {rule.help_url ? (
          <a className="ui-out" href={rule.help_url} target="_blank" rel="noreferrer">
            How to fix it <Icon name="external" size={12} />
            <span className="visually-hidden"> (opens in a new tab)</span>
          </a>
        ) : null}
      </div>
      <div className="ui-block">
        <h3 className="ui-block-title">On {plural(p.places.length, 'view')}</h3>
        <ul className="ui-tests">
          {shown.map((at) => {
            const to = mapOf(at.view, at.control)
            return (
              <li key={at.view} className="is-line">
                {to ? (
                  <RouteLink className="row-link mono" to={to}>
                    {at.view}
                  </RouteLink>
                ) : (
                  <span className="mono">{at.view}</span>
                )}
                {p.places.length > 1 && at.state !== p.state ? <StateMark state={at.state} /> : null}
              </li>
            )
          })}
        </ul>
        {left > 0 ? <p className="muted">and {plural(left, 'more view')}</p> : null}
      </div>
      <dl className="ui-facts">
        {(
          [
            ['Element', elementText(p)],
            ['Selector', p.selector],
            ['Success criteria', rule.wcag.map(criterionText).join(', ')],
            ['Rule', [p.rule, p.tool].filter(Boolean).join(', ')],
            ['Times on a view', p.count > 1 ? `up to ${p.count}` : ''],
          ] as const
        )
          .filter(([, value]) => value)
          .map(([key, value]) => (
            <div key={key}>
              <dt>{key}</dt>
              <dd className={key === 'Selector' ? 'mono' : ''}>{value}</dd>
            </div>
          ))}
      </dl>
    </>
  )
}

const RowHead = ({ problem: p, title }: { problem: AccessProblem; title: string }) => (
  <>
    <span className="ui-fold-tag">
      <SeverityMark severity={p.severity} />
    </span>
    <span className="ui-fold-name">
      <span className="clip">{title}</span>
      <span className="clip ln-quiet">{elementText(p)}</span>
    </span>
    <StateMark state={p.state} />
    <span className="ui-fold-end ln-quiet">
      {p.places.length === 1 && p.places[0] ? (
        <ViewName view={p.places[0].view} />
      ) : (
        plural(p.places.length, 'view')
      )}
    </span>
  </>
)

const problemId = (id: string): string => `problem-${id}`

type RowsProps = {
  rows: readonly AccessProblem[]
  rest: string
  textsOf: TextsOf
  canRead: boolean
  mapOf: DetailProps['mapOf']
  focus: TestsFocus
  onFocus: SurfaceProps['onFocus']
}

const ProblemRows = ({ rows, rest, textsOf, canRead, mapOf, focus, onFocus }: RowsProps) => {
  const { shown, more } = usePaged(rows, rest)
  const open = rows.find((p) => p.id === focus.problem)
  const listed = open && !shown.includes(open) ? [open, ...shown] : shown
  const { problem: _problem, ...closed } = focus
  return (
    <>
      <ul className="ui-folds">
        {listed.map((p) => {
          const rule = textsOf(p)
          return (
            <Fold
              key={p.id}
              anchor={problemId(p.id)}
              open={p === open}
              onToggle={() => onFocus(p === open ? closed : { ...focus, problem: p.id })}
              head={<RowHead problem={p} title={rule.title} />}
            >
              <Detail problem={p} rule={rule} canRead={canRead} mapOf={mapOf} />
            </Fold>
          )
        })}
      </ul>
      {more}
    </>
  )
}

const RuleRows = ({ rules, to }: { rules: readonly AccessRule[]; to: (id: string) => string }) => {
  const { shown, more } = usePaged(rules, REST)
  return (
    <>
      <Table className="ln-table e2e-table e2e-lines" label="Accessibility rules that found something" sticky>
        <thead>
          <tr>
            <Th>Rule</Th>
            <Th className="ui-w-severity">Severity</Th>
            <Th className="ui-w-criteria e2e-opt-signs" tip="Success criteria of the WCAG, with their level.">
              Criteria
            </Th>
            <Th num className="e2e-w-tight e2e-opt-attempts">
              Views
            </Th>
            <Th num className="e2e-w-num">
              Problems
            </Th>
          </tr>
        </thead>
        <tbody>
          {shown.map((r) => (
            <tr key={`${r.tool} ${r.id}`}>
              <Td label="Rule">
                <RowName to={to(r.id)} tip={`${r.title} (${r.id}, ${r.tool})`} sub={r.id}>
                  {r.title}
                </RowName>
              </Td>
              <Td label="Severity">
                <SeverityMark severity={r.severity} />
              </Td>
              <Td label="Criteria" className="mono e2e-opt-signs">
                {criteriaOf(r) || '–'}
              </Td>
              <Td label="Views" className="col-num mono e2e-opt-attempts">
                {r.views}
              </Td>
              <Td label="Problems" className="col-num mono">
                {r.problems || '–'}
              </Td>
            </tr>
          ))}
        </tbody>
      </Table>
      {more}
    </>
  )
}

const severityFacet = (rated: Parameters<typeof severitiesIn>[0]): Facet => ({
  key: 'severity',
  label: 'Severity',
  options: severitiesIn(rated),
  labels: Object.fromEntries(severities.map((s) => [s, severityOf(s).label])),
})

const facetsOf = (problems: readonly AccessProblem[], textsOf: TextsOf): Facet[] => {
  const rules = facet(problems.map((p) => p.rule))
  const titles = new Map(problems.map((p) => [p.rule, textsOf(p).title]))
  const states = changeStates.filter((s) => problems.some((p) => p.state === s))
  return [
    severityFacet(problems),
    { key: 'rule', label: 'Rule', options: rules, labels: Object.fromEntries(titles) },
    {
      key: 'state',
      label: 'State',
      options: states,
      labels: Object.fromEntries(states.map((s) => [s, stateOf(s)?.label ?? s])),
    },
  ]
}

const Lists = ({ data, run, focus, onFocus, link }: SurfaceProps & { data: Known }) => {
  const room = useRoomForLists(48)
  const facts = useRunQuery(run).currentData?.run ?? run
  const views = useRunInterface(run).currentData?.views
  const textsOf = useMemo(() => ruleTexts(data.rules), [data])
  const mapped = useMemo(() => new Set((views ?? []).map((v) => v.view)), [views])
  const options = lists.filter(
    (l) => (l !== 'fixed' || data.change !== null) && (l !== 'review' || data.review > 0),
  )
  const asked = data.problems.find((p) => p.id === focus.problem)
  const list = options.find((l) => l === focus.list) ?? (asked?.review ? 'review' : 'problems')
  const sure = data.problems.filter((p) => !p.review)
  const broken = data.rules.filter((r) => r.problems > 0)
  const rules = broken.filter((r) => matchesRule(r, focus))
  const all = {
    problems: sure,
    fixed: data.fixed,
    review: data.problems.filter((p) => p.review),
    rules: sure.filter((p) => rules.some((r) => r.id === p.rule && r.tool === p.tool)),
  }[list]
  const rows = list === 'rules' ? all : all.filter((p) => matchesProblem(p, textsOf(p).title, focus))
  const count = { problems: sumOf(data.total), rules: broken.length, fixed: all.length, review: data.review }[
    list
  ]
  useEffect(
    function showAsked() {
      if (asked) document.getElementById(problemId(asked.id))?.scrollIntoView({ block: 'nearest' })
    },
    [asked],
  )
  const mapOf = (view: string, control: string): string | null =>
    mapped.has(view) ? link({ tool: INTERFACE, page: view, ...(control ? { control } : {}) }) : null
  const rest =
    all.length < count
      ? `The first ${all.length} of ${count} are in this page. The CSV file has all of them.`
      : REST
  const nothing = {
    problems: (
      <Empty title="No problem found">
        The tools found nothing on the views that they checked. They see only a part of what can be wrong: try
        the page with the keyboard and a screen reader too.
      </Empty>
    ),
    rules: <Empty title="No rule found a problem" />,
    fixed: <Empty title="Nothing was fixed">Every problem of the base run is still there.</Empty>,
    review: <Empty title="Nothing to review" />,
  }[list]
  const body = () => {
    if (count === 0) return nothing
    if (list === 'rules')
      return rules.length > 0 ? (
        <RuleRows rules={rules} to={(id) => link({ list: 'problems', rule: [id] })} />
      ) : (
        <NoMatch what="rule" focus={focus} onFocus={onFocus} />
      )
    if (rows.length === 0) return <NoMatch what="problem" focus={focus} onFocus={onFocus} />
    return (
      <ProblemRows
        rows={rows}
        rest={rest}
        textsOf={textsOf}
        canRead={data.can_read_detail}
        mapOf={mapOf}
        focus={focus}
        onFocus={onFocus}
      />
    )
  }
  return (
    <>
      <FilterBar
        facets={list === 'rules' ? [severityFacet(broken)] : facetsOf(all, textsOf)}
        search={list === 'rules' ? 'Search rules' : 'Search problems'}
        focus={focus}
        onFocus={onFocus}
      />
      <Cell
        id="access-view"
        size={room ? 'fill' : 'grow'}
        body="list"
        scroll={room}
        title={listTitle[list]}
        meta={isNarrowed(focus) ? `${(list === 'rules' ? rules : rows).length} of ${count}` : String(count)}
        info={listInfo[list]}
        actions={
          <>
            <Segmented<List>
              label="Lists about accessibility"
              value={list}
              options={options.map((l) => ({ value: l, label: listLabel[l] }))}
              onChange={(l) => {
                document.querySelector('#access-view > .cell-body')?.scrollTo({ top: 0 })
                onFocus({ list: l })
              }}
            />
            <CopyButton
              className="e2e-copy"
              text={() => problemsForAI(data, rows, textsOf, facts, location.href)}
              subject="problems for AI"
              label="Copy problems for AI"
              disabled={list === 'fixed' || rows.length === 0}
            />
            <CsvButton
              path={paths.problems}
              params={{ repo: run.repo, id: run.id, attempt: run.attempt }}
              name="the problems of this run"
            />
          </>
        }
      >
        <Fragment key={list}>{body()}</Fragment>
      </Cell>
    </>
  )
}

/** The accessibility problems of the pages that the tests of a run checked: what is new, what is there and what was fixed. */
export const RunAccess = (props: SurfaceProps) => {
  const asked = useRunAccess(props.run)
  const data = asked.currentData
  if (!data) return <Unanswered asked={asked} title="Accessibility" />
  const doubts = <Doubts said={doubtsOf(data)} />
  const { total } = data
  if (total === null)
    return (
      <>
        {doubts}
        <NothingLeft
          title="Accessibility"
          headline="This run left no accessibility result"
          why="Check your pages with axe or pa11y in the tests you have, and keep the JSON that these tools write. The problems of all pages are here then, with the new ones apart from those that the base branch already has."
        />
      </>
    )
  const known: Known = { ...data, total }
  return (
    <>
      <Figures data={known} link={props.link} />
      {doubts}
      <Lists {...props} data={known} />
    </>
  )
}
