import { useState } from 'react'
import { runHref } from '../../app/route'
import { plural } from '../../lib/format'
import { runIdLabel } from '../../lib/runName'
import {
  Badge,
  Button,
  Cell,
  ClipLink,
  CopyButton,
  ErrorState,
  Icon,
  Note,
  RelativeTime,
  RouteLink,
  Skeleton,
  type IconName,
  type Tone,
} from '../../ui'
import {
  amount,
  baseName,
  closedText,
  doubtsOf,
  groupsOf,
  isLost,
  isWhole,
  noBaseText,
  silentText,
  tallyOf,
  type GroupId,
  type TestGroup,
} from '../e2e/compareDerive'
import { pullForAI } from '../e2e/compareForAI'
import type { ComparedTest, PullTests, RunComparison, ToolComparison } from '../e2e/compareTypes'
import { ms, notOn, suiteOf, titleOf } from '../e2e/derive'
import { OutcomeIcon } from '../e2e/parts'
import type { Outcome } from '../e2e/types'
import { stackName } from '../e2e/stacks'
import { PrInterface } from '../interface/PrInterface'
import type { PullInterface, PullRunInterface } from '../interface/types'
import './prTests.css'

const SHOWN = 6
const MOST = 50

const REASON =
  'What the change did to the tests is read whole beside the workflows: new failures come first and long lists fold behind one row.'

const mark: Partial<Record<GroupId, { label: (base: string) => string; tone: Tone }>> = {
  new: { label: () => 'New', tone: 'danger' },
  unknown: { label: notOn, tone: 'neutral' },
  flaky_new: { label: () => 'Newly flaky', tone: 'warn' },
  known: { label: () => 'Known', tone: 'neutral' },
  quarantined: { label: () => 'Quarantined', tone: 'neutral' },
  fixed: { label: () => 'Fixed', tone: 'ok' },
}

type Listed = { test: ComparedTest; outcome: Outcome; group: GroupId }

const listed = (groups: readonly TestGroup[]): Listed[] =>
  groups.flatMap((g) =>
    mark[g.id]
      ? g.tests.flatMap((test) => (test.outcome ? [{ test, outcome: test.outcome, group: g.id }] : []))
      : [],
  )

const counted: Partial<Record<GroupId, string>> = {
  flaky_known: 'flaky before too',
  flaky_unknown: 'flaky with nothing to compare with',
  flaky_gone: 'no longer flaky',
  added: 'added',
  removed: 'removed',
  changed: 'in changed files',
}

const restOf = (groups: readonly TestGroup[]): string => {
  const rest = groups.filter((g) => counted[g.id])
  const partial = rest.every((g) => g.partial)
  const said = rest.map((g) => `${partial ? g.count : amount(g)} ${counted[g.id]}`).join(', ')
  if (!said) return ''
  return partial ? `At least ${said}. ` : `${said.charAt(0).toUpperCase()}${said.slice(1)}. `
}

type State = { icon: IconName; tone: Tone; label: string }

const GOING: State = { icon: 'clock', tone: 'info', label: 'Still going' }
const MISSING: State = { icon: 'alert', tone: 'warn', label: 'Results are missing' }

const stateOf = (c: RunComparison, t: ToolComparison): State => {
  const aside = t.failed.quarantined?.count ?? 0
  if (t.totals.failed > aside) return { icon: 'x', tone: 'danger', label: 'Tests failed' }
  if (c.running) return GOING
  if (t.gaps.length > 0) return MISSING
  return { icon: 'check', tone: 'ok', label: aside > 0 ? 'Only quarantined tests failed' : 'No test failed' }
}

const Tallies = ({ tool }: { tool: ToolComparison }) => {
  const list = tallyOf(tool)
  const partial = list.every((t) => t.partial)
  return list.map((t, i) => (
    <span key={t.id} className="pr-test-tally">
      {t.partial && (i === 0 || !partial) ? <span>at least</span> : null}
      <Badge tone={t.tone}>{t.text}</Badge>
    </span>
  ))
}

const Head = ({ c, tool, state }: { c: RunComparison; tool?: ToolComparison; state: State }) => (
  <header className="pr-wf-head">
    <span className={`status-icon tone-${state.tone}`} role="img" aria-label={state.label}>
      <Icon name={state.icon} />
    </span>
    <h3 className="pr-wf-name">{c.workflow || 'Workflow'}</h3>
    {tool ? <span className="pr-test-line">{stackName(tool.framework)}</span> : null}
    <RouteLink
      className="mono goes"
      to={runHref({ repo: c.repo, id: c.run_id, attempt: c.run_attempt }, { tab: 'tests' })}
    >
      run {c.run_number > 0 ? `#${c.run_number}` : runIdLabel(c.run_id)}
    </RouteLink>
    {tool && !isLost(tool) ? (
      <>
        <Tallies tool={tool} />
        <span className="pr-wf-stats mono muted">
          {tool.totals.passed} of {tool.totals.tests} passed
          {tool.duration_ms === null ? '' : ` · ${ms(tool.duration_ms)}`}
        </span>
      </>
    ) : null}
  </header>
)

const TestRow = ({ test: t, outcome, group, to, base }: Listed & { to: string; base: string }) => {
  const label = mark[group]?.label(base)
  const suite = suiteOf(t)
  return (
    <li className={group === 'new' ? 'pr-test is-failed' : 'pr-test'}>
      <OutcomeIcon outcome={outcome} />
      <span className="pr-test-text">
        <ClipLink
          className="pr-test-name row-link"
          to={to}
          tip={
            <span className="pr-test-tip">
              <span>{t.title_path.join(' › ')}</span>
              <span>{[t.spec, t.project].filter(Boolean).join(' · ')}</span>
              {t.error ? <span className="mono">{t.error}</span> : null}
            </span>
          }
        >
          {suite ? (
            <>
              <span className="pr-test-suite">{suite}</span>
              <span className="pr-test-sep"> › </span>
            </>
          ) : null}
          <span>{titleOf(t)}</span>
        </ClipLink>
        {t.error ? <span className="pr-test-error mono clip">{t.error}</span> : null}
        <span className="pr-test-where muted clip">{[suite, t.project].filter(Boolean).join(' · ')}</span>
      </span>
      {label ? <Badge tone={mark[group]?.tone ?? 'neutral'}>{label}</Badge> : null}
      {t.project ? <span className="pr-test-project muted clip">{t.project}</span> : null}
      <span className="pr-job-time mono muted">{t.duration_ms === null ? '–' : ms(t.duration_ms)}</span>
      <span className="pr-job-go" aria-hidden>
        <Icon name="chevron-right" size={14} />
      </span>
    </li>
  )
}

const Against = ({ c, tool, now }: { c: RunComparison; tool: ToolComparison; now: number }) => {
  const { base } = tool
  if (!base) return <p className="pr-test-line muted">Nothing to compare with. {noBaseText(tool, c)}</p>
  return (
    <p className="pr-test-line muted">
      {groupsOf(tool).length === 0 && isWhole(tool) ? 'No difference from' : 'Compared with'}{' '}
      <RouteLink
        className="goes"
        to={runHref(
          { repo: c.repo, id: base.run_id, attempt: base.run_attempt },
          { tab: 'tests', tests: { tool: tool.framework } },
        )}
      >
        {baseName(c, base)}
      </RouteLink>
      , <RelativeTime at={base.at} now={now} />
    </p>
  )
}

const Tests = ({ c, tool }: { c: RunComparison; tool: ToolComparison }) => {
  const [open, setOpen] = useState(false)
  const groups = groupsOf(tool)
  const rows = listed(groups).slice(0, MOST)
  const cut = groups.reduce((n, g) => n + (mark[g.id] ? g.count : 0), 0) - rows.length
  const at = { repo: c.repo, id: c.run_id, attempt: c.run_attempt }
  const compare = { tool: tool.framework, view: 'compare' as const }
  return (
    <>
      {rows.length > 0 ? (
        <ul className="pr-jobs">
          {(open ? rows : rows.slice(0, SHOWN)).map((row) => (
            <TestRow
              key={row.test.id}
              {...row}
              base={tool.base ? c.base_branch : ''}
              to={runHref(at, { tab: 'tests', tests: { ...compare, test: row.test.id } })}
            />
          ))}
        </ul>
      ) : null}
      {rows.length > SHOWN ? (
        <Button
          variant="ghost"
          icon={open ? 'chevron-down' : 'chevron-right'}
          aria-expanded={open}
          onClick={() => setOpen(!open)}
        >
          {open ? 'Show fewer tests' : `Show ${plural(rows.length - SHOWN, 'more test')}`}
        </Button>
      ) : null}
      <p className="pr-test-line muted">
        {restOf(groups)}
        {cut > 0 ? `${plural(cut, 'more test')} ${cut === 1 ? 'is' : 'are'} not listed. ` : ''}
        <RouteLink className="goes" to={runHref(at, { tab: 'tests', tests: compare })}>
          Open the comparison
        </RouteLink>
      </p>
    </>
  )
}

const ToolSection = ({ c, tool, now }: { c: RunComparison; tool: ToolComparison; now: number }) => {
  const closed = closedText(c, tool)
  return (
    <section className="pr-wf" aria-label={`${c.workflow}, ${stackName(tool.framework)}`}>
      <Head c={c} tool={tool} state={stateOf(c, tool)} />
      {isLost(tool) ? null : <Against c={c} tool={tool} now={now} />}
      {doubtsOf({ ...c, runs: [tool] }, tool.framework).map((text) => (
        <Note key={text} icon="alert">
          {text}
        </Note>
      ))}
      {closed ? <Note icon="info">{closed}</Note> : null}
      {isLost(tool) ? null : <Tests c={c} tool={tool} />}
    </section>
  )
}

const SilentRun = ({ c }: { c: RunComparison }) => (
  <section className="pr-wf" aria-label={c.workflow}>
    <Head c={c} state={c.running ? GOING : MISSING} />
    <p className="pr-test-line muted">{silentText(c)}</p>
  </section>
)

const Body = ({ pull, now, ui }: { pull: PullTests; now: number; ui: readonly PullRunInterface[] }) => (
  <div className="pr-wfs">
    {pull.runs.map((c) =>
      c.runs.length > 0 ? (
        c.runs.map((tool) => (
          <ToolSection key={`${c.run_id}-${tool.framework}`} c={c} tool={tool} now={now} />
        ))
      ) : (
        <SilentRun key={c.run_id} c={c} />
      ),
    )}
    <PrInterface repo={pull.repo} runs={ui} />
    {pull.reading > 0 ? (
      <div className="pr-test-wait">
        <Note icon="clock">
          Reading the test reports of {plural(pull.reading, 'run')} and of the runs before. This page checks
          again by itself.
        </Note>
        {pull.runs.length === 0 ? <Skeleton lines={4} /> : null}
      </div>
    ) : null}
    {pull.not_read > 0 ? (
      <p className="pr-test-line muted">
        {plural(pull.not_read, 'more run')} of this commit {pull.not_read === 1 ? 'was' : 'were'} not checked
        for tests.
      </p>
    ) : null}
  </div>
)

export type PrTestsProps = {
  answer: {
    currentData?: PullTests | undefined
    isError: boolean
    error?: unknown
    reading: boolean
    refetch: () => unknown
  }
  ui?: PullInterface | null | undefined
  now: number
}

/** What a pull request did to the tests of every stack: each run of its latest commit against the base, new failures first, every row opening its test, and then what it did to the interface. Absent while nothing says that there are tests. */
export const PrTests = ({ answer, ui, now }: PrTestsProps) => {
  const { currentData: pull, isError, error, reading, refetch } = answer
  const failed = !pull && isError && !reading
  const surfaces = ui?.runs ?? []
  if (!failed && (!pull || (pull.runs.length === 0 && pull.reading === 0 && surfaces.length === 0)))
    return null
  const tools = pull?.runs.flatMap((c) => c.runs) ?? []
  return (
    <Cell
      id="pr-tests"
      size="flow"
      reason={REASON}
      title="Tests"
      meta={pull && pull.runs.length > 0 ? plural(pull.runs.length, 'run') : undefined}
      info="Each run of the latest commit against the newest earlier run of the same workflow with test reports on the base branch. A test opens in its run."
      actions={
        pull && tools.length > 0 ? (
          <CopyButton
            text={() => pullForAI(pull, location.href)}
            subject="tests for AI"
            label="Copy for AI"
          />
        ) : undefined
      }
    >
      {pull ? (
        <Body pull={pull} now={now} ui={surfaces} />
      ) : (
        <ErrorState error={error} onRetry={() => void refetch()} />
      )}
    </Cell>
  )
}
