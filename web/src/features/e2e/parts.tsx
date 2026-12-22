import { useState, type ReactNode } from 'react'
import { parseAnsi } from '../../lib/ansi'
import { plural } from '../../lib/format'
import { ClipText } from '../fleet/ClipText'
import { docsAction } from '../onboarding/empty'
import {
  Badge,
  Button,
  ClipLink,
  Icon,
  Note,
  RepoName,
  RollupBar,
  Skeleton,
  Tip,
  Tooltip,
  type IconName,
  type Tone,
} from '../../ui'
import {
  frameworkLabel,
  ms,
  notableText,
  outcomeLabel,
  outcomeTone,
  suiteOf,
  titleOf,
  totalsText,
  withCarried,
} from './derive'
import {
  outcomes,
  type E2ERun,
  type E2ETest,
  type FailureAge,
  type FlakySign,
  type Framework,
  type Outcome,
  type Totals,
} from './types'

export const outcomeIcon: Record<Outcome, IconName> = {
  failed: 'x',
  flaky: 'refresh',
  not_run: 'slash',
  skipped: 'skip',
  passed: 'check',
}

/** The result of a test as an icon with its name for a screen reader and in a tooltip. */
export const OutcomeIcon = ({ outcome, size = 16 }: { outcome: Outcome; size?: number }) => (
  <Tooltip title={outcomeLabel[outcome]}>
    {({ onPointerEnter, onPointerLeave }) => (
      <span
        className={`status-icon tone-${outcomeTone[outcome]}`}
        role="img"
        aria-label={outcomeLabel[outcome]}
        onPointerEnter={onPointerEnter}
        onPointerLeave={onPointerLeave}
      >
        <Icon name={outcomeIcon[outcome]} size={size} />
      </span>
    )}
  </Tooltip>
)

type RowNameProps = {
  to: string | null
  tip: ReactNode
  lead?: string
  trail?: string
  repo?: string | undefined
  sub: string
  children: ReactNode
}

/** The name of a row, which opens it unless `to` is null: `lead`, the name and `trail` on one line, where the lead is cut before the name, and on a narrow page the name alone with `sub` under it, for all that does not fit there. A fleet row names its `repo` under it while the Repository column is hidden. */
export const RowName = ({ to, tip, lead, trail, repo, sub, children }: RowNameProps) => {
  const name = (
    <>
      {lead ? <span className="e2e-name-lead">{lead}</span> : null}
      {lead ? <span className="e2e-name-sep"> › </span> : null}
      <span className="e2e-name-own">{children}</span>
      {trail ? <span className="e2e-name-trail ln-quiet"> {trail}</span> : null}
    </>
  )
  return (
    <span className="e2e-name">
      {to === null ? (
        <Tooltip title={tip}>
          {(bind) => (
            <span className="ln-name clip" tabIndex={0} {...bind}>
              {name}
            </span>
          )}
        </Tooltip>
      ) : (
        <ClipLink className="ln-name row-link" to={to} tip={tip}>
          {name}
        </ClipLink>
      )}
      <span className="e2e-name-sub ln-quiet">
        {repo ? (
          <span className="e2e-name-repo clip">
            <RepoName repo={repo} />
          </span>
        ) : null}
        {repo && sub ? <span className="e2e-name-dot">{' · '}</span> : null}
        <span className="e2e-name-rest clip">{sub}</span>
      </span>
    </span>
  )
}

/** The skeleton of a panel; while the server still reads the reports of the run it says so, and that the page asks again. */
export const Waiting = ({
  reading,
  lines,
  action,
}: {
  reading: boolean
  lines: number
  action?: ReactNode
}) => (
  <div className="e2e-wait">
    {reading ? (
      <Note icon="clock" action={action}>
        Reading the test reports of this run from its artifacts. This page checks again by itself.
      </Note>
    ) : null}
    <Skeleton lines={lines} />
  </div>
)

type Named = Pick<E2ETest, 'title_path' | 'project'>

type TestNameProps = { test: Named; to: string; meta: string; signs?: string; repo?: string | undefined }

/** The name of a test in a row, after the suites it is in; `meta` closes its tooltip and `signs` the line under it on a phone. */
export const TestName = ({ test, to, meta, signs = '', repo }: TestNameProps) => {
  const suite = suiteOf(test)
  return (
    <RowName
      to={to}
      tip={
        <span className="ln-tip">
          <span>{test.title_path.join(' › ')}</span>
          <span className="ln-tip-meta">{meta}</span>
        </span>
      }
      {...(suite ? { lead: suite } : {})}
      repo={repo}
      sub={[signs, suite, test.project].filter(Boolean).join(' · ')}
    >
      {titleOf(test)}
    </RowName>
  )
}

type FlagProps = { icon: IconName; tone: 'danger' | 'warn' | 'neutral'; word?: string; children: string }

/** One fact about a row as an icon, explained in a tooltip and to a screen reader; its `word` shows beside it only where the name of the row keeps its room. */
export const RowFlag = ({ icon, tone, word, children }: FlagProps) => (
  <Tooltip title={children}>
    {(bind) => (
      <span
        className={word ? `badge tone-${tone} e2e-tag` : `e2e-flag is-${tone}`}
        role="img"
        aria-label={word ? `${word}. ${children}` : children}
        tabIndex={0}
        {...bind}
      >
        <Icon name={icon} size={word ? 12 : 14} />
        {word ? <span className="e2e-tag-word">{word}</span> : null}
      </span>
    )}
  </Tooltip>
)

/** The results of many tests as one bar and the counts that matter; the tooltip has every count. */
export const ResultBar = ({ totals, carried = 0 }: { totals: Totals; carried?: number }) => {
  const every = withCarried(totalsText(totals), carried, 'an earlier attempt')
  return (
    <span className="e2e-result">
      <RollupBar
        label={every}
        segments={outcomes.map((o) => ({
          tone: outcomeTone[o],
          count: totals[o] ?? 0,
          label: outcomeLabel[o],
        }))}
      />
      <ClipText className="ln-quiet" tip={every}>
        {withCarried(notableText(totals), carried)}
      </ClipText>
    </span>
  )
}

type Mark = { label: string; tone: Tone; tip: string }

const ageMark: Record<FailureAge, Mark> = {
  new: { label: 'New', tone: 'danger', tip: 'The newest earlier result on the base branch passed.' },
  known: {
    label: 'Known',
    tone: 'neutral',
    tip: 'It already failed in the newest earlier result on the base branch.',
  },
  unknown: {
    label: 'No history',
    tone: 'neutral',
    tip: 'The newest runs of the base branch have no result of this test.',
  },
}

const signMark: Record<FlakySign, Mark> = {
  retry_in_run: {
    label: 'On retry',
    tone: 'warn',
    tip: 'It failed, then passed on a retry of the same run.',
  },
  mixed_on_commit: {
    label: 'Mixed',
    tone: 'warn',
    tip: 'Separate runs of one commit both failed and passed this test.',
  },
}

type Marked = Pick<
  E2ETest,
  'broken' | 'failure' | 'flaky_reasons' | 'duplicate' | 'expected' | 'outcome' | 'from_attempt'
>

/** The marks of a test beside its result, most urgent first: the age of a failure, broken, each flaky sign on its own, a run on several machines, an expected failure and a result from an earlier attempt of the run. */
export const marksOf = (t: Marked): Mark[] => [
  ...(t.failure ? [ageMark[t.failure]] : []),
  ...(t.broken
    ? [
        {
          label: 'Broken',
          tone: 'danger' as const,
          tip: 'At least the last two runs on the base branch failed after a pass.',
        },
      ]
    : []),
  ...t.flaky_reasons.map((r) => signMark[r]),
  ...(t.duplicate
    ? [
        {
          label: '2+ machines',
          tone: 'neutral' as const,
          tip: 'It ran on more than one machine of this run, and the worst result counts. A matrix of systems does that on purpose; the shards of one suite should not.',
        },
      ]
    : []),
  ...(t.expected === 'failed' && t.outcome === 'passed'
    ? [
        {
          label: 'Expected failure',
          tone: 'neutral' as const,
          tip: 'The test is marked to fail, and it did.',
        },
      ]
    : []),
  ...(t.from_attempt
    ? [
        {
          label: `From attempt ${t.from_attempt}`,
          tone: 'neutral' as const,
          tip: `Its result is from attempt ${t.from_attempt} of this run; this attempt has no newer one.`,
        },
      ]
    : []),
]

const MarkBadge = ({ label, tone, tip }: Mark) => (
  <Badge tone={tone} title={tip}>
    {label}
  </Badge>
)

/** Says if a failure is new, already known or has nothing to be compared with. */
export const AgeBadge = ({ age }: { age: FailureAge }) => <MarkBadge {...ageMark[age]} />

/** The marks of a test as badges; past `max` one badge counts the rest and its tooltip names them. */
export const TestMarks = ({ test, max = Infinity }: { test: Marked; max?: number }) => {
  const marks = marksOf(test)
  const rest = marks.slice(max)
  return (
    <>
      {marks.slice(0, max).map((m) => (
        <MarkBadge key={m.label} {...m} />
      ))}
      {rest.length > 0 ? (
        <Badge tone="neutral" title={rest.map((m) => m.label).join(', ')}>
          {`+${rest.length}`}
        </Badge>
      ) : null}
    </>
  )
}

/** The mark of a test whose report has screenshots or videos of it. */
export const PicturesMark = ({ count }: { count: number }) =>
  count > 0 ? (
    <Tip tip={plural(count, 'screenshot or video', 'screenshots and videos')}>
      <Icon name="image" size={14} className="e2e-pictures" />
      <span className="visually-hidden">Has pictures</span>
    </Tip>
  ) : null

/** A fact the report does not carry, with how to get it; it stands where a number would and is never a zero. */
export const Missing = ({ how }: { how: string }) => (
  <Tip tip={how}>
    <span className="e2e-na">n/a</span>
  </Tip>
)

/** A duration in a row, or the mark of a fact no report carries: a spec that never ran and a test that was always skipped have none. */
export const Took = ({ value }: { value: number | null }) =>
  value === null ? <Missing how="No report has a time for this." /> : ms(value)

/** The way to a report with every fact, by the tool that wrote it. */
export const fullReport: Record<Framework, string> = {
  playwright: 'Upload the Playwright blob report (reporter: blob) for the full detail.',
  cypress: 'Add the result writer of the setup guide to cypress.config.js for the full detail.',
}

/** The page of the guide with the reporter, the configuration and the upload step of each tool. */
export const setUpReports = docsAction('guide/27-end-to-end-tests.md', 'Read how to set it up')

/** Why a fact of a run is absent and how to get it: a JUnit file never carries it, another report left it out. */
export const fullReportFor = ({ framework, limited }: Pick<E2ERun, 'framework' | 'limited'>): string =>
  `${limited ? `The JUnit file of ${frameworkLabel[framework]} does not carry this.` : `${frameworkLabel[framework]} did not report this.`} ${fullReport[framework]}`

/** Text written by a test: colour codes become styled text nodes, and nothing in it can become markup. */
export const TermText = ({ children }: { children: string }) => (
  <>
    {parseAnsi(children).map((r, i) => (
      <span
        key={i}
        className={[r.tone ? `term-${r.tone}` : '', r.bold ? 'term-bold' : '', r.dim ? 'term-dim' : '']
          .filter(Boolean)
          .join(' ')}
      >
        {r.text}
      </span>
    ))}
  </>
)

const PAGE = 100

/** The most rows a list puts in the page, so that a list of thousands never makes it slow. */
export const MOST_ROWS = 300

/** How many of the `total` rows of a list are in the page. `more` ends the list: a button for the next ones, or from `MOST_ROWS` on what is not shown, with `rest` for where to find it. */
export const useRowLimit = (total: number, rest = ''): { limit: number; more: ReactNode } => {
  const [limit, setLimit] = useState(PAGE)
  const left = total - limit
  if (left <= 0) return { limit, more: null }
  return {
    limit,
    more:
      limit >= MOST_ROWS ? (
        <p className="e2e-more muted">
          The first {limit} of {total} rows are shown. {rest}
        </p>
      ) : (
        <p className="e2e-more">
          <Button variant="ghost" onClick={() => setLimit(limit + PAGE)}>
            Show {Math.min(PAGE, left)} more of {left}
          </Button>
        </p>
      ),
  }
}

/** Shows a long list a page at a time; `more` ends it, or is null when every row is there. */
export const usePaged = <T,>(rows: readonly T[], rest = ''): { shown: readonly T[]; more: ReactNode } => {
  const { limit, more } = useRowLimit(rows.length, rest)
  return { shown: rows.slice(0, limit), more }
}
