import { useState, type ReactNode } from 'react'
import { runHref } from '../../app/route'
import { plural } from '../../lib/format'
import { runIdLabel } from '../../lib/runName'
import {
  Badge,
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
import { causeParts } from '../e2e/causeText'
import { pullForAI } from '../e2e/compareForAI'
import type { ComparedTest, PullTests, RunComparison, ToolComparison } from '../e2e/compareTypes'
import { ms, notOn, suiteOf, titleOf } from '../e2e/derive'
import { OutcomeIcon, setUpReports } from '../e2e/parts'
import type { Outcome } from '../e2e/types'
import { listText, stackName } from '../e2e/stacks'
import { PrInterface } from '../interface/PrInterface'
import type { PullInterface, PullRunInterface } from '../interface/types'
import { GuidedEmpty } from '../onboarding/empty'
import { Caret } from '../run/Caret'
import { Fold } from './Fold'
import './prTests.css'

const SHOWN = 6
const MOST = 50

const INFO =
  'Each run of the latest commit against the newest earlier run of the same workflow with test reports on the base branch. A test opens in its run.'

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

/** What keeps each tool of a run from being compared whole. What several of them lack stands at the first one, with the names of the others. */
const doubtsByTool = (c: RunComparison): string[][] => {
  const own = c.runs.map((tool) => doubtsOf({ ...c, runs: [tool] }, tool.framework))
  return own.map((texts, i) =>
    texts
      .filter((text) => !own.slice(0, i).some((said) => said.includes(text)))
      .map((text) => {
        const others = c.runs.filter((_, k) => k > i && own[k]?.includes(text))
        if (others.length === 0) return text
        return `${text} The same goes for ${listText(others.map((t) => stackName(t.framework)))}.`
      }),
  )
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

const TestRow = ({ test: t, outcome, group, to, base }: Listed & { to: string; base: string }) => {
  const label = mark[group]?.label(base)
  const suite = suiteOf(t)
  const cause = t.error ? causeParts(t.error) : null
  return (
    <li className="pr-test">
      <OutcomeIcon outcome={outcome} size={14} />
      <span className="pr-test-text">
        <ClipLink
          className="pr-test-name row-link"
          to={to}
          tip={
            <span className="pr-test-tip">
              <span>{t.title_path.join(' › ')}</span>
              <span>{[t.spec, t.project].filter(Boolean).join(' · ')}</span>
              {cause ? <span className="pr-test-cause mono">{cause.name}</span> : null}
              {cause?.about ? <span className="mono">{cause.about}</span> : null}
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
        {cause ? (
          <span className="pr-test-error mono clip">
            {[cause.name, cause.about].filter(Boolean).join(' · ')}
          </span>
        ) : null}
        <span className="pr-test-where muted clip">{[suite, t.project].filter(Boolean).join(' · ')}</span>
      </span>
      <span className="pr-test-project muted clip">{t.project}</span>
      <span>{label ? <Badge tone={mark[group]?.tone ?? 'neutral'}>{label}</Badge> : null}</span>
      <span className="fold-row-time mono">{t.duration_ms === null ? '–' : ms(t.duration_ms)}</span>
    </li>
  )
}

const Against = ({ c, tool, now }: { c: RunComparison; tool: ToolComparison; now: number }) => {
  const { base } = tool
  if (!base) return <span>Nothing to compare with. {noBaseText(tool, c)}</span>
  return (
    <span>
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
    </span>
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
        <ul className="fold-rows">
          {(open ? rows : rows.slice(0, SHOWN)).map((row) => (
            <TestRow
              key={row.test.id}
              {...row}
              base={tool.base ? c.base_branch : ''}
              to={runHref(at, { tab: 'tests', tests: { ...compare, test: row.test.id } })}
            />
          ))}
          {rows.length > SHOWN ? (
            <li>
              <button
                type="button"
                className="fold-row fold-rest"
                aria-expanded={open}
                onClick={() => setOpen(!open)}
              >
                <Caret open={open} />
                <span className="fold-row-name">
                  {open ? 'Show fewer tests' : plural(rows.length - SHOWN, 'more test')}
                </span>
              </button>
            </li>
          ) : null}
        </ul>
      ) : null}
      <p className="fold-why">
        {restOf(groups)}
        {cut > 0 ? `${plural(cut, 'more test')} ${cut === 1 ? 'is' : 'are'} not listed. ` : ''}
        <RouteLink className="goes" to={runHref(at, { tab: 'tests', tests: compare })}>
          Open the comparison
        </RouteLink>
      </p>
    </>
  )
}

type EntryProps = {
  c: RunComparison
  tool?: ToolComparison
  state: State
  end?: ReactNode
  foot?: ReactNode
  children: ReactNode
}

const Entry = ({ c, tool, state, end, foot, children }: EntryProps) => {
  const [open, setOpen] = useState(true)
  const name = [c.workflow || 'Workflow', tool ? stackName(tool.framework) : ''].filter(Boolean).join(' · ')
  return (
    <Fold
      open={open}
      onFold={() => setOpen(!open)}
      label={`Tests of ${name}`}
      leads
      mark={
        <span className={`status-icon tone-${state.tone}`} role="img" aria-label={state.label}>
          <Icon name={state.icon} size={14} />
        </span>
      }
      name={
        <ClipLink
          className="fold-name row-link"
          to={runHref(
            { repo: c.repo, id: c.run_id, attempt: c.run_attempt },
            { tab: 'tests', ...(tool ? { tests: { tool: tool.framework } } : {}) },
          )}
          tip={name}
        >
          {name}
        </ClipLink>
      }
      end={end}
      foot={
        <>
          <span className="mono">{c.run_number > 0 ? `#${c.run_number}` : runIdLabel(c.run_id)}</span>
          {foot}
        </>
      }
    >
      {children}
    </Fold>
  )
}

type ToolEntryProps = { c: RunComparison; tool: ToolComparison; doubts: readonly string[]; now: number }

const ToolEntry = ({ c, tool, doubts, now }: ToolEntryProps) => {
  const closed = closedText(c, tool)
  const lost = isLost(tool)
  return (
    <Entry
      c={c}
      tool={tool}
      state={stateOf(c, tool)}
      end={
        lost ? null : (
          <span className="mono">
            {tool.totals.passed} of {tool.totals.tests} passed
            {tool.duration_ms === null ? '' : ` · ${ms(tool.duration_ms)}`}
          </span>
        )
      }
      foot={
        lost ? null : (
          <>
            <Tallies tool={tool} />
            <Against c={c} tool={tool} now={now} />
          </>
        )
      }
    >
      {doubts.map((text) => (
        <Note key={text} icon="alert">
          {text}
        </Note>
      ))}
      {closed ? <Note icon="info">{closed}</Note> : null}
      {lost ? null : <Tests c={c} tool={tool} />}
    </Entry>
  )
}

const RunEntries = ({ c, now }: { c: RunComparison; now: number }) => {
  if (c.runs.length === 0)
    return (
      <Entry c={c} state={c.running ? GOING : MISSING}>
        <p className="fold-why">{silentText(c)}</p>
      </Entry>
    )
  const doubts = doubtsByTool(c)
  return c.runs.map((tool, i) => (
    <ToolEntry key={tool.framework} c={c} tool={tool} doubts={doubts[i] ?? []} now={now} />
  ))
}

const Body = ({ pull, now, ui }: { pull: PullTests; now: number; ui: readonly PullRunInterface[] }) => (
  <>
    <ul className="folds" aria-label="Tests by run">
      {pull.runs.map((c) => (
        <RunEntries key={c.run_id} c={c} now={now} />
      ))}
    </ul>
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
      <p className="folds-more pr-test-line muted">
        {plural(pull.not_read, 'more run')} of this commit {pull.not_read === 1 ? 'was' : 'were'} not checked
        for tests.
      </p>
    ) : null}
  </>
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

/** What a pull request did to the tests of every stack: each run of its latest commit against the base, new failures first, every row opening its test, and then what it did to the interface. Without a report it says how to send one. */
export const PrTests = ({ answer, ui, now }: PrTestsProps) => {
  const { currentData: pull, isError, error, reading, refetch } = answer
  const surfaces = ui?.runs ?? []
  const nothing = pull !== undefined && pull.runs.length === 0 && surfaces.length === 0
  const waits = nothing ? pull.reading + pull.looking > 0 : !pull
  const none = nothing && !waits
  const tools = pull?.runs.flatMap((c) => c.runs) ?? []
  return (
    <Cell
      id="pr-tests"
      size="fill"
      {...(none ? {} : { body: 'list' as const })}
      title="Tests"
      meta={pull && pull.runs.length > 0 ? plural(pull.runs.length, 'run') : undefined}
      info={INFO}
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
      {none ? (
        <GuidedEmpty
          title="No test report on this commit"
          why={`${pull.not_read > 0 ? `${plural(pull.not_read, 'run')} of it could not be looked into. ` : ''}Upload the report of the tests as an artifact, whatever tool wrote it. This tab then says which tests this pull request broke, which ones it repaired and which ones failed before.`}
          action={setUpReports}
        />
      ) : pull && (!waits || pull.reading > 0) ? (
        <Body pull={pull} now={now} ui={surfaces} />
      ) : !pull && isError && !reading ? (
        <ErrorState error={error} onRetry={() => void refetch()} />
      ) : (
        <Skeleton lines={8} />
      )}
    </Cell>
  )
}
