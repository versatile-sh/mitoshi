import { useMemo } from 'react'
import { href, runHref } from '../../app/route'
import { exact } from '../../lib/chart/forms/exact'
import { roomFor, useFirstRows } from '../../lib/firstRows'
import { count, dateTime, duration, pct, shortSha } from '../../lib/format'
import { nameOf } from '../../lib/repo'
import { RELATIVE_TICK_MS, useNow } from '../../lib/now'
import { USUAL_COUNTS } from '../../lib/usual'
import { Badge, Cell, ClipLink, RelativeTime, RepoName, Segmented, Skeleton, Table, Td, Th } from '../../ui'
import { CsvLink } from '../performance/CsvLink'
import { Evidence } from '../performance/Evidence'
import { Missing } from '../performance/Missing'
import { NothingFound } from '../performance/NothingFound'
import { partialLine, readsLine } from '../performance/reads'
import type { PanelSize } from '../performance/ViewBody'
import {
  bySwing,
  isComparable,
  moved,
  runsOf,
  wayOf,
  type Change,
  type FleetTrends,
  type Group,
} from './fleet'

export const trendLists = ['since', 'workflows', 'repositories'] as const
/** What the list of Trends shows: the runs since which something changed, or the range beside the one before it. */
export type TrendList = (typeof trendLists)[number]

const infos: Record<TrendList, string> = {
  since:
    'The first run since which a workflow takes longer or less than before. One slow run is not a change: the runs after it have to differ from those before it by more than they usually differ from each other. Runs are compared with runs of the same event only.',
  workflows:
    'Each workflow beside the same length of time just before, those with the most time gained or lost first.',
  repositories:
    'Each repository beside the same length of time just before, those with the most time gained or lost first.',
}

const at = (iso: string): string => dateTime(Date.parse(iso))

const scopeHref = (repo: string, workflow?: string): string =>
  href({ name: 'trends', only: repo, ...(workflow ? { workflow } : {}) })

const changeKey = (c: Change): string => `${c.repo}/${c.workflow}/${c.event}/${c.at}`

const Steps = ({ changes }: { changes: readonly Change[] }) => {
  const now = useNow(RELATIVE_TICK_MS)
  const { rows, waiting } = useFirstRows(changes, changeKey)
  return (
    <Table
      label="Workflows that got slower or faster"
      className="trend-steps"
      density="tight"
      sticky
      stack="lines"
    >
      <thead>
        <tr>
          <th scope="col">Workflow</th>
          <th scope="col">Since</th>
          <Th num tip="The time half of the runs took at most, before the change and after it.">
            Usual
          </Th>
          <Th num>Change</Th>
          <Th num tip="How many runs were compared, before the change and after it.">
            Runs
          </Th>
        </tr>
      </thead>
      <tbody style={roomFor(waiting)}>
        {rows.map((c) => (
          <tr key={changeKey(c)}>
            <Td className="col-main">
              <span className="pf-pair">
                <ClipLink
                  className="dt-name row-link"
                  to={scopeHref(c.repo, c.workflow)}
                  tip={`${c.repo} · ${c.workflow}`}
                >
                  <RepoName repo={c.repo} /> · {c.workflow}
                </ClipLink>
                <span className="pf-sub clip">{runsOf(c)}</span>
              </span>
            </Td>
            <Td label="Since">
              <span className="trend-first">
                <ClipLink
                  className="goes"
                  to={runHref(c.run)}
                  tip={`Run #${c.number} of ${nameOf(c.repo)}, commit ${shortSha(c.sha)}, the first of the change`}
                >
                  #{c.number} <span className="mono">{shortSha(c.sha)}</span>
                </ClipLink>
                <span className="muted">
                  <RelativeTime at={c.at} now={now} />
                </span>
              </span>
            </Td>
            <Td className="col-num mono" label="Usual" unit="usually">
              {duration(c.before)} to {duration(c.after)}
            </Td>
            <Td className="col-num col-lead" label="Change">
              <Badge tone={wayOf(c) === 'slower' ? 'warn' : 'ok'}>
                {`${Math.abs(Math.round(c.deltaPct))}% ${wayOf(c)}`}
              </Badge>
            </Td>
            <Td className="col-num mono" label="Runs" unit="runs">
              {c.runsBefore} to {c.runsAfter}
            </Td>
          </tr>
        ))}
      </tbody>
    </Table>
  )
}

const groupKey = (g: Group): string => `${g.repo}/${g.workflow}`

type FigureProps = { label: string; unit: string; value: number | null; say: (v: number) => string }

const Figure = ({ label, unit, value, say }: FigureProps) => (
  <Td className={value === null ? 'col-num mono is-none' : 'col-num mono'} label={label} unit={unit}>
    {value === null ? <Missing /> : say(value)}
  </Td>
)

const Swing = ({ g }: { g: Group }) => {
  const delta = moved(g)
  return (
    <Td className={delta === null ? 'col-num mono is-none' : 'col-num col-lead mono'} label="Change">
      {delta === null ? <Missing /> : <span className={`trend-delta tone-${delta.tone}`}>{delta.text}</span>}
    </Td>
  )
}

const Compared = ({ groups, by }: { groups: readonly Group[]; by: 'workflows' | 'repositories' }) => {
  const sorted = useMemo(() => bySwing(groups), [groups])
  const { rows, waiting } = useFirstRows(sorted, groupKey)
  const workflows = by === 'workflows'
  const compared = groups.some((g) => moved(g) !== null)
  return (
    <Table
      label={
        compared ? 'Compared with the period before' : `Runs by ${workflows ? 'workflow' : 'repository'}`
      }
      className={compared ? 'trend-groups' : 'trend-groups is-alone'}
      density="tight"
      sticky
      stack="lines"
    >
      <thead>
        <tr>
          <th scope="col">{workflows ? 'Workflow' : 'Repository'}</th>
          <Th num>Runs</Th>
          <Th num tip={USUAL_COUNTS}>
            Usual
          </Th>
          {compared ? (
            <Th
              num
              tip="Of the usual time, against the same length of time just before. Not known with fewer than five runs on a side."
            >
              Change
            </Th>
          ) : null}
          <Th num tip="95 of 100 of the same runs took this long or less.">
            Slowest 5%
          </Th>
          <Th
            num
            tip="Runs that passed, out of those that passed or failed. Cancelled and skipped runs do not count."
          >
            Success
          </Th>
        </tr>
      </thead>
      <tbody style={roomFor(waiting)}>
        {rows.map((g) => (
          <tr key={groupKey(g)}>
            <Td className="col-main">
              <ClipLink
                className="dt-name row-link"
                to={scopeHref(g.repo, workflows ? g.workflow : undefined)}
                tip={workflows ? `${g.repo} · ${g.workflow}` : g.repo}
              >
                <RepoName repo={g.repo} />
                {workflows ? ` · ${g.workflow}` : null}
              </ClipLink>
            </Td>
            <Td className="col-num mono" label="Runs" unit={g.now.runs === 1 ? 'run' : 'runs'}>
              {exact('count', g.now.runs)}
            </Td>
            <Figure label="Usual" unit="usually" value={g.now.p50} say={duration} />
            {compared ? <Swing g={g} /> : null}
            <Figure label="Slowest 5%" unit="slowest 5%" value={g.now.p95} say={duration} />
            <Figure label="Success" unit="passed" value={g.now.successPct} say={pct} />
          </tr>
        ))}
      </tbody>
    </Table>
  )
}

const labelOf = (list: TrendList, data: FleetTrends | undefined): string =>
  ({
    since: data ? `Since when ${count(data.changes.length)}` : 'Since when',
    workflows: 'By workflow',
    repositories: 'By repository',
  })[list]

type Scope = { repo: boolean; workflow: boolean }

const fits = (list: TrendList, { repo, workflow }: Scope): boolean =>
  list === 'since' || !(list === 'repositories' ? repo : workflow)

/** The list to start on: the changes when there is one, otherwise the comparison, which always has something to say. One that compares what the page is narrowed to gives way to the other. */
export const listOf = (
  asked: TrendList | undefined,
  data: FleetTrends | undefined,
  scope: Scope,
): TrendList => {
  const list = asked ?? (data?.changes.length === 0 ? 'workflows' : 'since')
  return [list, ...trendLists.slice(1)].find((l) => fits(l, scope)) ?? 'since'
}

/** `offered` are the lists to choose from, all of them when it is left out. */
export type WhatChangedProps = {
  data: FleetTrends | undefined
  first: boolean
  stale: boolean
  asked: TrendList | undefined
  scope: Scope
  offered?: readonly TrendList[]
  size: PanelSize
  csv: string
  onList: (list: TrendList) => void
}

/** What got slower or faster in the range: since which run, and by how much against the period before. */
export const WhatChanged = (p: WhatChangedProps) => {
  const { data, first, stale, asked, scope, offered = trendLists, size, csv, onList } = p
  const list = listOf(asked, data, scope)
  const reading = data !== undefined && data.reads.pending > 0
  const options = offered.filter((l) => fits(l, scope)).map((l) => ({ value: l, label: labelOf(l, data) }))
  return (
    <Cell
      id="trends-changes"
      title="What changed"
      size={size}
      info={infos[list]}
      data={list === 'since' ? data?.changes : data?.[list]}
      stale={stale}
      actions={
        <>
          {options.length > 1 ? (
            <Segmented label="Show" value={list} options={options} onChange={onList} />
          ) : null}
          {list === 'since' ? <CsvLink to={csv} part /> : null}
        </>
      }
    >
      {first || !data || (list === 'since' && data.changes.length === 0 && reading) ? (
        <Skeleton lines={6} />
      ) : list === 'since' && data.changes.length === 0 ? (
        <NothingFound
          title="No workflow got slower or faster"
          why="A change is named when the runs after it differ from those before it by more than their usual spread, and by at least 15% and 20 seconds, with five runs on each side."
          seen={{
            count: data.workflows.filter(isComparable).length,
            unknown: 'Too few runs to say what changed',
            missing: readsLine(data.reads),
          }}
        />
      ) : (
        <div className="pf-slot">
          {list === 'since' ? <Steps changes={data.changes} /> : <Compared groups={data[list]} by={list} />}
          <Evidence lines={[readsLine(data.reads), partialLine(data.partialBefore, at)]} />
        </div>
      )}
    </Cell>
  )
}
