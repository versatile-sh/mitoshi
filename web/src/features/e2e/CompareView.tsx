import type { ReactNode } from 'react'
import { runHref, type TestsFocus } from '../../app/route'
import { useNow } from '../../lib/now'
import { Empty, ErrorState, Note, RelativeTime, RouteLink, Skeleton } from '../../ui'
import './compare.css'
import {
  baseName,
  closedText,
  compared,
  doubtsOf,
  groupsOf,
  keptRows,
  noBaseText,
  quietText,
  type Place,
} from './compareDerive'
import { CompareRows, isCut, type ShownGroup } from './CompareRows'
import type { CompareBase, RunComparison, ToolComparison } from './compareTypes'
import { count, frameworkLabel, isFiltered, ms, UNKNOWN } from './derive'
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
  const now = useNow()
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
      <Fact name="Tests">{change(String(base.totals.tests), String(tool.totals.tests))}</Fact>
      <Fact name="Failed">{change(String(base.totals.failed), String(tool.totals.failed))}</Fact>
      <Fact name="Flaky">{change(count(base.totals.flaky), count(tool.totals.flaky))}</Fact>
      <Fact name="Duration">{change(ms(base.duration_ms), ms(tool.duration_ms))}</Fact>
    </dl>
  )
}

const Doubts = ({ c, tool, place }: { c: RunComparison; tool: ToolComparison; place: Place }) => {
  const closed = closedText(c, tool)
  return (
    <>
      {doubtsOf(c, tool.framework, place).map((text) => (
        <Note key={text} icon="alert">
          {text}
        </Note>
      ))}
      {closed ? <Note icon="info">{closed}</Note> : null}
    </>
  )
}

const noPictures = () => 0

type ComparedToolProps = {
  c: RunComparison
  tool: ToolComparison
  shown: readonly ShownGroup[]
  place: Place
  to: (id: string) => string
  pictures?: (id: string) => number
  none: ReactNode
}

/** One tool of a comparison: the base with its totals, what may be missing, then the lists that are `shown`; `none` stands in when lists exist and none is shown. A test that only the base has opens there. */
export const ComparedTool = ({
  c,
  tool,
  shown,
  place,
  to,
  pictures = noPictures,
  none,
}: ComparedToolProps) => {
  const { base } = tool
  const quiet = quietText(tool, c)
  const toBase = (id: string): string =>
    base
      ? runHref(
          { repo: c.repo, id: base.run_id, attempt: base.run_attempt },
          { tab: 'tests', tests: { tool: tool.framework, test: id } },
        )
      : to(id)
  return (
    <div className="e2e-vs">
      <div className="e2e-vs-top">
        {base ? (
          <Facts c={c} tool={tool} base={base} />
        ) : (
          <Note icon="info">Nothing to compare with. {noBaseText(tool, c)}</Note>
        )}
        <Doubts c={c} tool={tool} place={place} />
      </div>
      {shown.length > 0 ? (
        <CompareRows
          groups={shown}
          branch={c}
          to={(t) => (t.outcome ? to(t.id) : toBase(t.id))}
          pictures={pictures}
        />
      ) : groupsOf(tool).length > 0 ? (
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
  none: ReactNode
}

/** What a run did to the tests of one tool against its base: the base with its totals, what may be missing, then each list with the failures that are new on top. */
export const CompareView = ({ report, answer, focus, to, none }: CompareViewProps) => {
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
  const tool = compared(c, report.framework)
  if (!tool)
    return (
      <Empty title="Not compared yet">
        The comparison of this run has no result of {frameworkLabel[report.framework]}.
      </Empty>
    )
  const here = new Map(report.tests.map((t) => [t.id, t]))
  const groups = groupsOf(tool).map((list): ShownGroup => ({
    list,
    kept: isFiltered(focus) ? keptRows(list.tests, focus, here) : null,
  }))
  return (
    <ComparedTool
      c={c}
      tool={tool}
      shown={groups.filter((g) => g.kept?.length !== 0 || isCut(g.list))}
      place="run"
      to={to}
      pictures={(id) => here.get(id)?.pictures ?? 0}
      none={none}
    />
  )
}
