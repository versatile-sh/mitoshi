import { Fragment, useState, type ReactNode } from 'react'
import { parseAnsi } from '../../lib/ansi'
import { plural, count as countText } from '../../lib/format'
import { ClipText } from '../fleet/ClipText'
import { quarantineText } from '../flaky/quarantine'
import type { Quarantine } from '../flaky/types'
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
  RouteLink,
  type TooltipBind,
} from '../../ui'
import { causeParts } from './causeText'
import {
  fileOf,
  isAside,
  ms,
  notableText,
  notOn,
  outcomeLabel,
  outcomeTone,
  suiteOf,
  titleOf,
  totalsText,
  withCarried,
} from './derive'
import {
  outcomes,
  type E2ETest,
  type FailureAge,
  type FlakySign,
  type Outcome,
  type TestStat,
  type Totals,
} from './types'

export const outcomeIcon: Record<Outcome, IconName> = {
  failed: 'x',
  flaky: 'refresh',
  not_run: 'slash',
  skipped: 'skip',
  passed: 'check',
}

type OutcomeIconProps = { outcome: Outcome; size?: number; quiet?: boolean }

/** The result of a test as an icon with its name for a screen reader and in a tooltip; `quiet` leaves out the colour, for a failure that counts for nothing. */
export const OutcomeIcon = ({ outcome, size = 16, quiet = false }: OutcomeIconProps) => (
  <Tooltip title={outcomeLabel[outcome]}>
    {({ onPointerEnter, onPointerLeave }) => (
      <span
        className={`status-icon tone-${quiet ? 'neutral' : outcomeTone[outcome]}`}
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
  path?: boolean
  trail?: string
  repo?: string | undefined
  sub: ReactNode
  children: ReactNode
}

const unsplit = (text: string): string => text.replaceAll(' · ', '\u00a0· ')

const LONG_WORD = /\S{20,}/g
const INSIDE_A_WORD = /(?<=[_/.:-])(?=[\p{L}\d])|(?<=\p{Ll})(?=\p{Lu})/u
const HERE = '\u200b'

/** A name whose long words break after a sign or before a capital letter, and not at any letter. */
export const LongName = ({ children }: { children: string }) =>
  children
    .replaceAll(LONG_WORD, (word) => word.split(INSIDE_A_WORD).join(HERE))
    .split(HERE)
    .map((piece, i) => (
      <Fragment key={i}>
        {i > 0 ? <wbr /> : null}
        {piece}
      </Fragment>
    ))

/** The name of a row, which opens it unless `to` is null: `lead`, the name and `trail` on one line, where the lead is cut before the name, and on a narrow page the name alone with `sub` under it, for all that does not fit there. With `path` the lead and the name are one path. A fleet row names its `repo` under it while the Repository column is hidden. */
export const RowName = ({ to, tip, lead, path = false, trail, repo, sub, children }: RowNameProps) => {
  const name = (
    <>
      {lead ? <span className={`e2e-name-lead${path ? ' is-path' : ''}`}>{lead}</span> : null}
      {lead && !path ? <span className="e2e-name-sep"> › </span> : null}
      <span className="e2e-name-own">
        {typeof children === 'string' ? <LongName>{children}</LongName> : children}
      </span>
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
        {repo && sub ? <span className="e2e-name-dot">{unsplit(' · ')}</span> : null}
        <span className="e2e-name-rest clip">{typeof sub === 'string' ? unsplit(sub) : sub}</span>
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

type TestNameProps = {
  test: Named & Pick<E2ETest, 'spec'>
  to: string
  meta: string
  signs?: string
  place?: string
  repo?: string | undefined
}

/** The name of a row with its marks beside it, which take a line of their own only where the whole name leaves them no room. */
export const Marked = ({ marks, children }: { marks: ReactNode; children: ReactNode }) => (
  <span className="e2e-marked">
    {children}
    <span className="e2e-signs">{marks}</span>
  </span>
)

/** The name of a test in a row, after the suites it is in; `meta` closes its tooltip, and `signs` starts and `place` ends the line under it, with its file when no suite holds it. */
export const TestName = ({ test, to, meta, signs = '', place = test.project, repo }: TestNameProps) => {
  const suite = suiteOf(test)
  const file = test.spec === titleOf(test) ? '' : fileOf(test.spec)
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
      sub={[signs, suite || file, place].filter(Boolean).join(' · ')}
    >
      {titleOf(test)}
    </RowName>
  )
}

const isCut = (el: Element): boolean =>
  [...(el.closest('tr') ?? el).querySelectorAll('.clip:not(.e2e-line-error)')].some(
    (line) => line.scrollWidth > line.clientWidth,
  )

type RowTipProps = { tip: ReactNode; always?: boolean; children: (bind: TooltipBind) => ReactNode }

/** The tooltip of a row of tests, which speaks only when the row has no room for its name or its place: one that repeats the row covers its neighbours for nothing. `always` is for a text that the row does not have. */
export const RowTip = ({ tip, always = false, children }: RowTipProps) => (
  <Tooltip title={tip}>
    {({ onPointerEnter, onFocus, ...bind }) =>
      children({
        ...bind,
        onPointerEnter: (e) => {
          if (always || isCut(e.currentTarget)) onPointerEnter(e)
        },
        onFocus: (e) => {
          if (always || isCut(e.currentTarget)) onFocus(e)
        },
      })
    }
  </Tooltip>
)

type TestLineProps = {
  test: Named
  to: string
  meta: string
  place?: string
  error?: string | null
  repo?: string | undefined
  current?: boolean
  children?: ReactNode
}

/** One test in a list, read the same way everywhere: its name with its marks, which are the children, then where it belongs, then the first words of its error. */
export const TestLine = ({
  test,
  to,
  meta,
  place = '',
  error,
  repo,
  current = false,
  children,
}: TestLineProps) => (
  <span className="e2e-line">
    <span className="e2e-line-top">
      <RowTip
        tip={
          <span className="ln-tip">
            <span>{test.title_path.join(' › ')}</span>
            <span className="ln-tip-meta">{meta}</span>
          </span>
        }
      >
        {(bind) => (
          <RouteLink className="clip ln-name row-link" to={to} current={current} {...bind}>
            {titleOf(test)}
          </RouteLink>
        )}
      </RowTip>
      {children}
    </span>
    {repo || place ? (
      <span className="e2e-line-place">
        {repo ? (
          <span className="e2e-line-repo">
            <RepoName repo={repo} />
          </span>
        ) : null}
        {place ? <span className="clip">{place}</span> : null}
      </span>
    ) : null}
    {error ? <ErrorLine text={error} /> : null}
  </span>
)

/** Says that a whole row opens, where its name has no line under it. */
export const RowGo = () => <Icon name="chevron-right" size={14} className="e2e-row-go" />

/** The first words of an error on one line; the whole of it is in the test, which the row opens. */
export const ErrorLine = ({ text }: { text: string }) => {
  const { name, about } = causeParts(text)
  return <span className="e2e-line-error clip mono">{[name, about].filter(Boolean).join(' · ')}</span>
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

/** What a test is over many runs, beside its name: broken on the default branch, or set aside. */
export const StatMarks = ({ test: t }: { test: Pick<TestStat, 'broken' | 'quarantine'> }) => (
  <>
    {t.broken ? (
      <Badge tone="danger" title="At least the last two runs on the default branch failed after a pass.">
        Broken
      </Badge>
    ) : null}
    {t.quarantine ? (
      <Badge tone={isAside(t) ? 'neutral' : 'warn'} title={quarantineText(t.quarantine)}>
        {isAside(t) ? 'Quarantined' : 'Quarantine ended'}
      </Badge>
    ) : null}
  </>
)

type ResultBarProps = { totals: Totals; carried?: number; quiet?: boolean }

/** The results of many tests as one bar and the counts that matter; the tooltip has every count, and `quiet` leaves it out inside a row that has its own. */
export const ResultBar = ({ totals, carried = 0, quiet = false }: ResultBarProps) => {
  const every = withCarried(totalsText(totals), carried, 'an earlier attempt')
  const text = withCarried(notableText(totals), carried)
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
      {quiet ? (
        <span className="ln-quiet clip">{text}</span>
      ) : (
        <ClipText className="ln-quiet" tip={every}>
          {text}
        </ClipText>
      )}
    </span>
  )
}

type Mark = { label: string; tone: Tone; tip: string }

const ageMarks = (age: FailureAge, base: string): Mark[] => {
  const branch = base || 'the base branch'
  const tip = `The newest earlier result on ${branch} passed.`
  if (age === 'new') return [{ label: 'New', tone: 'danger', tip }]
  if (age === 'known')
    return [
      {
        label: 'Known',
        tone: 'neutral',
        tip: `It already failed in the newest earlier result on ${branch}.`,
      },
    ]
  const label = notOn(base)
  return label
    ? [{ label, tone: 'neutral', tip: `The newest runs of ${base} have no result of this test.` }]
    : []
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
  | 'broken'
  | 'failure'
  | 'flaky_reasons'
  | 'duplicate'
  | 'expected'
  | 'outcome'
  | 'from_attempt'
  | 'quarantine'
>

const asideMark = (q: Quarantine): Mark => ({
  label: q.expired ? 'Quarantine ended' : 'Quarantined',
  tone: q.expired ? 'warn' : 'neutral',
  tip: quarantineText(q),
})

/** The marks of a test beside its result, most urgent first: a quarantine, the age of a failure, broken, each flaky sign on its own, a run on several machines, an expected failure and a result from an earlier attempt of the run. `base` is the branch that the failures were compared with, empty without one. */
export const marksOf = (t: Marked, base = ''): Mark[] => [
  ...(t.quarantine ? [asideMark(t.quarantine)] : []),
  ...(t.failure ? ageMarks(t.failure, base) : []),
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

/** Says if a failure is new, already known or of a test that `base` does not have; nothing when there is no base to compare with. */
export const AgeBadge = ({ age, base }: { age: FailureAge; base: string }) =>
  ageMarks(age, base).map((m) => <MarkBadge key={m.label} {...m} />)

/** The marks of a test as badges; past `max` one badge counts the rest and its tooltip names them. */
export const TestMarks = ({
  test,
  base = '',
  max = Infinity,
}: {
  test: Marked
  base?: string
  max?: number
}) => {
  const marks = marksOf(test, base)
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
export const PicturesMark = ({ count: pictures }: { count: number }) =>
  pictures > 0 ? (
    <Tip tip={plural(pictures, 'screenshot or video', 'screenshots and videos')}>
      <Icon name="image" size={14} className="e2e-pictures" />
      <span className="visually-hidden">Has pictures</span>
    </Tip>
  ) : null

/** A fact the report does not carry, with how to get it; it stands where a number would and is never a zero. */
export const Missing = ({ how, what = 'n/a' }: { how: string; what?: string }) => (
  <Tip tip={how}>
    <span className="e2e-na">{what}</span>
  </Tip>
)

/** A duration in a row, or the mark of a fact no report carries: a spec that never ran and a test that was always skipped have none. */
export const Took = ({ value }: { value: number | null }) =>
  value === null ? <Missing how="No report has a time for this." /> : ms(value)

/** The page of the guide with the reporter, the configuration and the upload step of each tool. */
export const setUpReports = docsAction('guide/27-end-to-end-tests.md', 'Read how to set it up')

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

/** How many of the `total` rows of a list are in the page. `more` ends the list: a button for the next ones, or from `MOST_ROWS` on what is not shown, with `rest` for where to find it. A list of which the server sent only the first rows has `all` of them there. */
export const useRowLimit = (total: number, rest = '', all = total): { limit: number; more: ReactNode } => {
  const [limit, setLimit] = useState(PAGE)
  const left = total - limit
  if (left <= 0 && all <= total) return { limit, more: null }
  return {
    limit,
    more:
      left <= 0 || limit >= MOST_ROWS ? (
        <p className="e2e-more muted">
          The first {countText(Math.min(limit, total))} of {plural(all, 'row')} are shown. {rest}
        </p>
      ) : (
        <p className="e2e-more">
          <Button variant="ghost" onClick={() => setLimit(limit + PAGE)}>
            Show {Math.min(PAGE, left)} more of {countText(left)}
          </Button>
        </p>
      ),
  }
}

/** Shows a long list a page at a time; `more` ends it, or is null when every row is there. `all` counts the rows of a list of which `rows` are only the first. */
export const usePaged = <T,>(
  rows: readonly T[],
  rest = '',
  all = rows.length,
): { shown: readonly T[]; more: ReactNode } => {
  const { limit, more } = useRowLimit(rows.length, rest, all)
  return { shown: rows.slice(0, limit), more }
}
