import { useMemo, type ReactNode } from 'react'
import { useRunQuery } from '../../api/api'
import { count as thousands, plural } from '../../lib/format'
import { Empty, Stat, StatGrid } from '../../ui'
import { Beside, useBeside } from '../e2e/Beside'
import { facet } from '../e2e/derive'
import { CopyItem, ListBar, SaveItem } from '../e2e/ListBar'
import {
  baseName,
  byRule,
  doubtsOf,
  isGoing,
  matchesProblem,
  noBaseText,
  ruleTexts,
  severitiesIn,
  severityCounts,
  severityOf,
  stateOf,
  sumOf,
} from './derive'
import { problemsForAI } from './forAI'
import { paths, useRunAccess, useRunInterface } from './interfaceApi'
import { OpenProblem } from './OpenProblem'
import {
  cleared,
  Doubts,
  filtersOf,
  isNarrowed,
  NoMatch,
  NothingLeft,
  Unanswered,
  type Facet,
  type SurfaceProps,
} from './parts'
import { ProblemList, type TextsOf } from './ProblemList'
import { ACCESSIBILITY, INTERFACE } from './sources'
import {
  changeStates,
  severities,
  type AccessProblem,
  type RunAccess as Answer,
  type SeverityCount,
} from './types'

const LIST = 'access-view'

const lists = ['problems', 'fixed', 'review'] as const
type List = (typeof lists)[number]

const listLabel: Record<List, string> = {
  problems: 'Problems',
  fixed: 'Fixed',
  review: 'To review',
}

const listTitle: Record<List, string> = {
  problems: 'Accessibility problems',
  fixed: 'Fixed since the base run',
  review: 'For a person to judge',
}

const listInfo: Record<List, string> = {
  problems:
    'One rule about one element is one problem, however many views have the element, and the problems of a rule are together. New ones are first, then the worst. New means that the base run checked the same view and did not find it.',
  fixed: 'Problems of the base run that are gone from views which this run checked too.',
  review:
    'Elements that the tool could not decide about, such as text over a picture. They are in no number of this page.',
}

const REST = 'Filter the list, or save all of it as CSV.'

type Known = Answer & { total: SeverityCount[] }

const checkedText = (data: Answer): string => {
  const failed = data.checks.reduce((n, c) => n + c.failed, 0)
  const tools = data.tools.map((t) => [t.name, t.version].filter(Boolean).join(' ')).join(', ')
  return [`by ${tools}`, failed > 0 ? `${plural(failed, 'check')} failed` : ''].filter(Boolean).join(', ')
}

const Figures = ({ data, link }: { data: Known; link: SurfaceProps['link'] }) => {
  const { base, change, total } = data
  const soFar = isGoing(data) ? ' so far' : ''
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
                value: thousands(change.fresh),
                tone: change.fresh > 0 ? ('danger' as const) : ('neutral' as const),
                sub:
                  `against ${baseName(base)}` +
                  (change.unknown > 0 ? `, ${thousands(change.unknown)} not compared` : ''),
                ...(change.fresh > 0
                  ? { drill: { to: link({ state: ['new'] }), label: 'List the new problems' } }
                  : {}),
              })}
        />
        <Stat
          id="access-problems"
          title="Problems"
          info="One rule about one element is one problem, however many views have the element. The severity is the word of the tool; no score is made of it."
          value={thousands(count)}
          tone={count === 0 ? 'neutral' : grave ? 'danger' : 'warn'}
          sub={`${count === 0 ? 'on the views that were checked' : severityCounts(total)}${soFar}`}
        />
        <Stat
          id="access-fixed"
          title="Fixed"
          info="Problems of the base run that are gone from views which this run checked too."
          {...(change === null
            ? { off: 'Not available without a base run.' }
            : {
                value: thousands(change.fixed),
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
          value={thousands(checked)}
          sub={checkedText(data)}
        />
      </StatGrid>
    </div>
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

const nothing: Record<List, ReactNode> = {
  problems: (
    <Empty title="No problem found">
      The tools found nothing on the views that they checked. They see only a part of what can be wrong: try
      the page with the keyboard and a screen reader too.
    </Empty>
  ),
  fixed: <Empty title="Nothing was fixed">Every problem of the base run is still there.</Empty>,
  review: <Empty title="Nothing to review" />,
}

const Lists = ({ data, run, focus, onFocus, link }: SurfaceProps & { data: Known }) => {
  const beside = useBeside()
  const facts = useRunQuery(run).currentData?.run ?? run
  const views = useRunInterface(run).currentData?.views
  const textsOf = useMemo(() => ruleTexts(data.rules), [data])
  const mapped = useMemo(() => new Set((views ?? []).map((v) => v.view)), [views])
  const known = data.problems.find((p) => p.id === focus.problem)
  const asked = lists.find((l) => l === focus.list)
  const list = asked ?? (known?.review ? 'review' : 'problems')
  const all: readonly AccessProblem[] = {
    problems: data.problems.filter((p) => !p.review),
    fixed: data.fixed,
    review: data.problems.filter((p) => p.review),
  }[list]
  const count = { problems: sumOf(data.total), fixed: all.length, review: data.review }[list]
  const filled = { problems: true, fixed: data.fixed.length > 0, review: data.review > 0 }
  const options = lists.filter((l) => filled[l] || l === list)
  const rows = all.filter((p) => matchesProblem(p, textsOf(p).title, focus))
  const order = byRule(rows).flatMap((g) => g.problems)
  const { problem: _problem, ...bare } = focus
  const id = focus.problem ?? (beside ? order[0]?.id : undefined)
  const open = id === undefined ? undefined : all.find((p) => p.id === id)
  const close = () => onFocus(bare)
  const mapOf = (view: string, control: string): string | null =>
    mapped.has(view) ? link({ tool: INTERFACE, page: view, ...(control ? { control } : {}) }) : null
  const rest =
    all.length < count
      ? `The first ${thousands(all.length)} of ${thousands(count)} are in this page. The CSV file has all of them.`
      : REST
  const body =
    count === 0 ? (
      nothing[list]
    ) : rows.length === 0 ? (
      <NoMatch what="problem" focus={focus} onFocus={onFocus} />
    ) : (
      <ProblemList
        problems={rows}
        rest={rest}
        textsOf={textsOf}
        open={open?.id}
        to={(problem) => link({ ...bare, problem })}
      />
    )
  return (
    <>
      <ListBar<List>
        switcher={
          options.length > 1
            ? {
                label: 'Lists about accessibility',
                value: list,
                options: options.map((l) => ({ value: l, label: listLabel[l] })),
                onChange: (l) => {
                  document.querySelector(`#${LIST} > .cell-body`)?.scrollTo({ top: 0 })
                  onFocus({ list: l })
                },
                title: listTitle[list],
                about: listInfo[list],
              }
            : undefined
        }
        search={{
          label: 'Search problems',
          q: focus.q,
          onSearch: (q) => onFocus({ ...focus, q }),
        }}
        filters={filtersOf(facetsOf(all, textsOf), focus)}
        onFilter={(key, value) => onFocus({ ...focus, [key]: value })}
        left={`${thousands(rows.length)} of ${plural(count, 'problem')}`}
        narrowed={isNarrowed(focus)}
        onClear={() => onFocus(cleared(focus))}
        more="More about the accessibility of this run"
        menu={(shut) => (
          <>
            <CopyItem
              text={() => problemsForAI(data, rows, textsOf, facts, location.href)}
              disabled={list === 'fixed' || rows.length === 0}
            >
              Copy problems for AI
            </CopyItem>
            <SaveItem
              path={paths.problems}
              params={{ repo: run.repo, id: run.id, attempt: run.attempt }}
              onDone={shut}
            >
              Save the problems as CSV
            </SaveItem>
          </>
        )}
      />
      <Beside
        id={LIST}
        className="is-problems"
        label={listTitle[list]}
        view={list}
        beside={beside}
        list={body}
        opened={
          open ? (
            <OpenProblem
              key={open.id}
              problem={open}
              rule={textsOf(open)}
              canRead={data.can_read_detail}
              mapOf={mapOf}
              onClose={beside ? undefined : close}
            />
          ) : null
        }
        openId={open?.id}
        openLabel="The open problem"
        name={open ? `Problem ${textsOf(open).title}` : 'Problem'}
        asked={focus.problem !== undefined}
        onClose={close}
      />
    </>
  )
}

/** The accessibility problems of the pages that the tests of a run checked: what is new, what is there and what was fixed. */
export const RunAccess = (props: SurfaceProps) => {
  const asked = useRunAccess(props.run)
  const data = asked.currentData
  if (!data) return <Unanswered asked={asked} title="Accessibility" />
  const doubts = <Doubts {...doubtsOf(data)} />
  const { total } = data
  if (total === null)
    return (
      <>
        {doubts}
        <NothingLeft
          source={ACCESSIBILITY}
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
