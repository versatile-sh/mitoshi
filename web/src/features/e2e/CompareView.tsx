import type { ReactNode } from 'react'
import { runHref, type TestsFocus } from '../../app/route'
import { count as countText } from '../../lib/format'
import { RELATIVE_TICK_MS, useNow } from '../../lib/now'
import { Empty, ErrorState, Note, RelativeTime, RouteLink, Skeleton, Table, Td, Th } from '../../ui'
import './compare.css'
import {
  baseName,
  closedText,
  comparedTools,
  doubtsOf,
  groupsOf,
  keptRows,
  noBaseText,
  quietText,
  type Place,
} from './compareDerive'
import { CompareRows, isCut, type ShownGroup } from './CompareRows'
import type { ComparedTest, CompareBase, RunComparison, ToolComparison } from './compareTypes'
import { count, isFiltered, ms, UNKNOWN } from './derive'
import { Missing } from './parts'
import { ALL_TOOLS, stackName } from './stacks'
import type { E2ERun } from './types'

const change = (before: string, now: string): string =>
  before === UNKNOWN && now === UNKNOWN ? UNKNOWN : `${before} → ${now}`

const Fact = ({ name, children }: { name: string; children: ReactNode }) => (
  <div>
    <dt>{name}</dt>
    <dd>{children}</dd>
  </div>
)

const Facts = ({ c, tool, base }: { c: RunComparison; tool: ToolComparison; base: CompareBase }) => {
  const now = useNow(RELATIVE_TICK_MS)
  const link = runHref(
    { repo: c.repo, id: base.run_id, attempt: base.run_attempt },
    { tab: 'tests', tests: { tool: tool.framework } },
  )
  return (
    <dl className="e2e-vs-facts">
      <Fact name="Base">
        <RouteLink to={link}>{baseName(c, base)}</RouteLink>
        <span className="muted">
          , <RelativeTime at={base.at} now={now} />
        </span>
      </Fact>
      <Fact name="Tests">{change(countText(base.totals.tests), countText(tool.totals.tests))}</Fact>
      <Fact name="Failed">{change(countText(base.totals.failed), countText(tool.totals.failed))}</Fact>
      <Fact name="Flaky">{change(count(base.totals.flaky), count(tool.totals.flaky))}</Fact>
      <Fact name="Duration">{change(ms(base.duration_ms), ms(tool.duration_ms))}</Fact>
    </dl>
  )
}

const Stacks = ({ c, tools }: { c: RunComparison; tools: readonly ToolComparison[] }) => {
  const run = { repo: c.repo, id: c.run_id, attempt: c.run_attempt }
  return (
    <Table className="ln-table e2e-table e2e-vs-stacks" label="Each stack against its base">
      <thead>
        <tr>
          <Th>Stack</Th>
          <Th className="e2e-w-place e2e-opt-project">Base</Th>
          <Th num className="e2e-w-count e2e-opt-attempts">
            Tests
          </Th>
          <Th num className="e2e-w-count">
            Failed
          </Th>
          <Th num className="e2e-w-place e2e-opt-project">
            Flaky
          </Th>
          <Th num className="e2e-w-place e2e-opt-signs">
            Duration
          </Th>
        </tr>
      </thead>
      <tbody>
        {tools.map(({ framework, base, totals, duration_ms, ...tool }) => (
          <tr key={framework}>
            <Td label="Stack">
              <RouteLink
                className="row-link"
                to={runHref(run, { tab: 'tests', tests: { tool: framework, view: 'compare' } })}
              >
                {stackName(framework)}
              </RouteLink>
            </Td>
            <Td label="Base" className="e2e-opt-project">
              {base ? (
                <span className="ln-quiet">{baseName(c, base)}</span>
              ) : (
                <Missing
                  how={noBaseText({ framework, base, totals, duration_ms, ...tool }, c)}
                  what="no base"
                />
              )}
            </Td>
            <Td label="Tests" className="col-num mono e2e-opt-attempts">
              {base ? change(countText(base.totals.tests), countText(totals.tests)) : countText(totals.tests)}
            </Td>
            <Td label="Failed" className="col-num mono">
              {base
                ? change(countText(base.totals.failed), countText(totals.failed))
                : countText(totals.failed)}
            </Td>
            <Td label="Flaky" className="col-num mono e2e-opt-project">
              {base ? change(count(base.totals.flaky), count(totals.flaky)) : count(totals.flaky)}
            </Td>
            <Td label="Duration" className="col-num mono e2e-opt-signs">
              {base ? change(ms(base.duration_ms), ms(duration_ms)) : ms(duration_ms)}
            </Td>
          </tr>
        ))}
      </tbody>
    </Table>
  )
}

type DoubtsProps = { c: RunComparison; tools: readonly ToolComparison[]; place: Place }

const Doubts = ({ c, tools, place }: DoubtsProps) => {
  const [first, ...rest] = tools
  const closed = tools.map((t) => closedText(c, t)).find(Boolean)
  return (
    <>
      {doubtsOf(c, first && rest.length === 0 ? first.framework : ALL_TOOLS, place).map((text) => (
        <Note key={text} icon="alert">
          {text}
        </Note>
      ))}
      {closed ? <Note icon="info">{closed}</Note> : null}
    </>
  )
}

const noPictures = () => 0

type ComparedListsProps = {
  c: RunComparison
  tools: readonly [ToolComparison, ...ToolComparison[]]
  shown: readonly ShownGroup[]
  place: Place
  to: (id: string) => string
  open?: string | undefined
  pictures?: (id: string) => number
  none: ReactNode
}

/** One tool of a comparison, or several together: each base with its totals, what may be missing, then the lists that are `shown`; `none` stands in when lists exist and none is shown. A test that only the base has opens there. */
export const ComparedLists = ({
  c,
  tools,
  shown,
  place,
  to,
  open,
  pictures = noPictures,
  none,
}: ComparedListsProps) => {
  const [first, ...rest] = tools
  const quiet = quietText(tools, c)
  const toBase = (t: ComparedTest): string => {
    const base = tools.find((x) => x.framework === t.framework)?.base
    return base
      ? runHref(
          { repo: c.repo, id: base.run_id, attempt: base.run_attempt },
          { tab: 'tests', tests: { tool: t.framework, test: t.id } },
        )
      : to(t.id)
  }
  return (
    <div className="e2e-vs">
      <div className="e2e-vs-top">
        {rest.length > 0 ? (
          <Stacks c={c} tools={tools} />
        ) : first.base ? (
          <Facts c={c} tool={first} base={first.base} />
        ) : (
          <Note icon="info">Nothing to compare with. {noBaseText(first, c)}</Note>
        )}
        <Doubts c={c} tools={tools} place={place} />
      </div>
      {shown.length > 0 ? (
        <CompareRows
          groups={shown}
          tools={tools.map((t) => t.framework)}
          branch={c}
          to={(t) => (t.outcome ? to(t.id) : toBase(t))}
          shown={open}
          pictures={pictures}
        />
      ) : groupsOf(...tools).length > 0 ? (
        none
      ) : (
        <Empty title={quiet.title}>{quiet.text}</Empty>
      )}
    </div>
  )
}

export type CompareViewProps = {
  report: E2ERun
  answer: {
    currentData?: RunComparison | undefined
    isError: boolean
    error?: unknown
    reading: boolean
    refetch: () => unknown
  }
  focus: TestsFocus
  to: (id: string) => string
  open?: string | undefined
  none: ReactNode
}

const shownGroups = (report: E2ERun, tools: readonly ToolComparison[], focus: TestsFocus): ShownGroup[] => {
  const here = new Map(report.tests.map((t) => [t.id, t]))
  return groupsOf(...tools)
    .map((list): ShownGroup => ({
      list,
      kept: isFiltered(focus) ? keptRows(list.tests, focus, here) : null,
    }))
    .filter((g) => g.kept?.length !== 0 || isCut(g.list))
}

/** The tests of this run in the order the comparison lists them. */
export const comparedOrder = (report: E2ERun, c: RunComparison | undefined, focus: TestsFocus): string[] =>
  c
    ? shownGroups(report, comparedTools(c, report.framework), focus).flatMap((g) =>
        (g.kept ?? g.list.tests).filter((t) => t.outcome !== null).map((t) => t.id),
      )
    : []

/** What a run did to its tests against the base: the base with its totals, what may be missing, then each list with the failures that are new on top. */
export const CompareView = ({ report, answer, focus, to, open, none }: CompareViewProps) => {
  const { currentData: c, isError, error, reading, refetch } = answer
  if (!c)
    return isError && !reading ? (
      <ErrorState error={error} onRetry={() => void refetch()} />
    ) : (
      <div className="e2e-wait">
        {reading ? (
          <Note icon="clock">
            Reading the test reports of this run and of the runs before it. This page checks again by itself.
          </Note>
        ) : null}
        <Skeleton lines={8} />
      </div>
    )
  const [first, ...rest] = comparedTools(c, report.framework)
  if (!first)
    return (
      <Empty title="Not compared yet">
        {report.framework === ALL_TOOLS
          ? 'The comparison of this run has no result yet.'
          : `The comparison of this run has no result of ${stackName(report.framework)}.`}
      </Empty>
    )
  const here = new Map(report.tests.map((t) => [t.id, t]))
  return (
    <ComparedLists
      c={c}
      tools={[first, ...rest]}
      shown={shownGroups(report, [first, ...rest], focus)}
      place="run"
      to={to}
      open={open}
      pictures={(id) => here.get(id)?.pictures ?? 0}
      none={none}
    />
  )
}
