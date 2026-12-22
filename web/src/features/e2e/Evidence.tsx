import type { RunKey } from '../../api/api'
import { dateTime, plural } from '../../lib/format'
import {
  AttemptStrip,
  Badge,
  Button,
  Cell,
  CodeBlock,
  Empty,
  ImageCompare,
  KeyValueList,
  LinkButton,
  MediaViewer,
  Note,
  tabIds,
  type AttemptItem,
  type CompareImage,
  type KeyValueItem,
  type MediaItem,
} from '../../ui'
import {
  attemptLabel,
  attemptName,
  attemptOutcome,
  ms,
  outcomeTone,
  ranOn,
  splitMedia,
  whyUnavailable,
  type Comparison,
} from './derive'
import { mediaUrl } from './e2eApi'
import { replayHref } from '../replay/entry'
import { ErrorBlock } from './ErrorBlock'
import { absentText, errorLines, missedText } from './evidence'
import { Missing, outcomeIcon } from './parts'
import { fullReportFor, unitHead } from './stacks'
import { rowsAboveFailure } from './stepPath'
import { Steps } from './Steps'
import type { E2EAttempt, E2EMedia, E2ERun, E2ETest } from './types'

const BASE = 'attempt'
const TRACE_FILE = 'trace.zip'
const WIDE_ERROR = 40

const compareImage = (run: RunKey, m: E2EMedia | null): CompareImage | null =>
  m === null
    ? null
    : { name: m.name, src: mediaUrl(run, m), ...(m.available ? {} : { off: whyUnavailable(m) }) }

const Compared = ({ run, c }: { run: RunKey; c: Comparison }) => (
  <ImageCompare
    label={`Screenshot comparison ${c.id}`}
    expected={compareImage(run, c.expected)}
    actual={compareImage(run, c.actual)}
    diff={compareImage(run, c.diff)}
    actions={
      c.actual?.available ? (
        <LinkButton href={mediaUrl(run, c.actual)} icon="download" download={c.actual.name}>
          Actual image
        </LinkButton>
      ) : undefined
    }
  />
)

const FileRow = ({ run, file, replay }: { run: RunKey; file: E2EMedia; replay: string }) => {
  const trace = file.kind === 'trace'
  const name = trace ? 'Trace' : file.kind === 'replay' ? 'Recording' : file.name
  if (!file.available)
    return (
      <Note icon="info">
        {name}: {whyUnavailable(file)}
      </Note>
    )
  return (
    <div className="e2e-file">
      <div className="e2e-file-head">
        <span className="clip">{name}</span>
        {file.replay ? (
          <LinkButton href={replay} icon="play" variant="secondary">
            Replay
          </LinkButton>
        ) : null}
        <LinkButton
          href={mediaUrl(run, file)}
          icon="download"
          variant="secondary"
          download={trace ? TRACE_FILE : file.name}
        >
          Download
        </LinkButton>
      </div>
      {trace && !file.replay ? (
        <CodeBlock code={`npx playwright show-trace ${TRACE_FILE}`} label="command that opens the trace" />
      ) : null}
    </div>
  )
}

const viewerItems = (run: RunKey, media: readonly E2EMedia[]): MediaItem[] =>
  media.flatMap((m) =>
    m.kind === 'image' || m.kind === 'video'
      ? [
          {
            id: m.id,
            kind: m.kind,
            name: m.name,
            src: mediaUrl(run, m),
            ...(m.available && m.inline ? {} : { off: whyUnavailable(m) }),
          },
        ]
      : [],
  )

const ELSEWHERE = 'The report has it for another attempt of this test only.'

/** A fact as a row: its value, `n/a` when only another attempt has it, and no row when no attempt does. */
const known = (key: string, value: string | null, elsewhere: boolean): KeyValueItem[] =>
  value === null ? (elsewhere ? [{ key, value: <Missing how={ELSEWHERE} /> }] : []) : [{ key, value }]

const factsOf = (t: E2ETest, a: E2EAttempt, all: readonly E2EAttempt[]): KeyValueItem[] => {
  const machine = ranOn(a, all)
  const shard = a.shard || (machine ? 0 : t.shards[0])
  const timed = all.some((x) => x.duration_ms !== null)
  return [
    {
      key: unitHead([t.framework]),
      value: <span className="mono e2e-wrap">{`${t.spec}${t.line ? `:${t.line}` : ''}`}</span>,
    },
    ...(machine ? [{ key: 'Machine', value: <span className="mono e2e-wrap">{machine}</span> }] : []),
    ...known('Ran in', a.from_attempt ? `Attempt ${a.from_attempt} of this run` : null, false),
    ...known('Project', t.project || null, false),
    ...known(
      'Started',
      a.started_at ? dateTime(Date.parse(a.started_at)) : null,
      all.some((x) => x.started_at !== null),
    ),
    ...(timed || t.duration_ms === null
      ? known('Time', a.duration_ms === null ? null : ms(a.duration_ms), timed)
      : [{ key: machine ? 'Time, slowest machine' : 'Time, all attempts', value: ms(t.duration_ms) }]),
    ...known(
      'Worker',
      a.worker === null ? null : String(a.worker),
      all.some((x) => x.worker !== null),
    ),
    ...known('Shard', shard ? String(shard) : null, false),
    ...(t.tags.length
      ? [
          {
            key: 'Tags',
            value: (
              <span className="e2e-signs is-wrapping">
                {t.tags.map((tag) => (
                  <Badge key={tag} tone="neutral">
                    {tag}
                  </Badge>
                ))}
              </span>
            ),
          },
        ]
      : []),
  ]
}

const stripItem = (a: E2EAttempt, i: number, all: readonly E2EAttempt[]): AttemptItem => {
  const outcome = attemptOutcome[a.status]
  const machine = ranOn(a, all)
  const retried = machine !== '' && all.filter((x) => x.machine === a.machine).length > 1
  const result = attemptLabel[a.status]
  return {
    value: String(i),
    label: machine || attemptName(a),
    detail: [
      ...(retried ? [attemptName(a), result.toLowerCase()] : [result]),
      ...(a.duration_ms === null ? [] : [ms(a.duration_ms)]),
    ].join(', '),
    icon: a.status === 'timed_out' ? 'clock' : outcomeIcon[outcome],
    tone: outcomeTone[outcome],
  }
}

const whyNoAttempt = (test: E2ETest, report: E2ERun): { title: string; text: string } => {
  if (test.outcome === 'not_run')
    return {
      title: 'This test was planned but never ran',
      text: 'The run stopped before it: a hook that failed, a failure limit, a timeout or a shard that ended early.',
    }
  if (test.outcome === 'skipped')
    return {
      title: 'This test was skipped',
      text: 'The report marks it as skipped, so there is no attempt to show.',
    }
  return { title: 'No attempt was reported', text: fullReportFor(report) }
}

const isIdle = (test: E2ETest, attempts: readonly E2EAttempt[]): boolean =>
  attempts.length === 0 ||
  ((test.outcome === 'not_run' || test.outcome === 'skipped') &&
    attempts.every((a) => a.errors.length + a.steps.length + a.media.length === 0))

const Pictures = ({ run, media }: { run: RunKey; media: readonly E2EMedia[] }) => {
  const items = viewerItems(run, media)
  return items.length === 0 ? null : (
    <Cell
      id="e2e-media"
      size="flow"
      reason="The pictures are whole beside the error and end level with it."
      title="Screenshots and video"
    >
      <MediaViewer label="Screenshots and video" items={items} />
    </Cell>
  )
}

const Errors = ({ attempt }: { attempt: E2EAttempt }) => (
  <Cell
    id="e2e-error"
    size="flow"
    reason="The error is read whole: a scroll of its own would cut the code frame."
    title="Error"
    {...(attempt.errors.length > 1 ? { meta: plural(attempt.errors.length, 'error') } : {})}
  >
    <div className="e2e-errors">
      {attempt.errors.map((e, i) => (
        <ErrorBlock key={i} error={e} />
      ))}
    </div>
  </Cell>
)

const FAR_ROWS = 8

const showFailedStep = (): void => {
  const row = document.querySelector<HTMLElement>('#e2e-steps [data-failed-step]')
  row?.scrollIntoView({ block: 'center' })
  row?.querySelector<HTMLElement>('.e2e-step-name')?.focus({ preventScroll: true })
}

const StepList = ({ attempt }: { attempt: E2EAttempt }) => (
  <Cell
    id="e2e-steps"
    actions={
      rowsAboveFailure(attempt.steps) > FAR_ROWS ? (
        <Button variant="ghost" icon="arrow-down" onClick={showFailedStep}>
          Go to the failed step
        </Button>
      ) : null
    }
    size="flow"
    reason="The steps are whole beside the error and the pictures; those with others inside start closed."
    title="Steps"
    meta={plural(attempt.steps.length, 'step')}
    info="The steps of this attempt in order, with the time each one took and when it began. A step with others inside opens and closes; at the start only the way to the failed step is open."
  >
    <Steps attempt={attempt} />
  </Cell>
)

export type EvidenceProps = {
  run: RunKey
  report: E2ERun
  test: E2ETest
  attempts: E2EAttempt[]
  specMedia: E2EMedia[]
  at: number
  onAttempt: (i: number) => void
}

/** The attempts of a test, when it had several, and the one on screen. A panel is drawn only for what the attempt has: the error over the steps and the pictures over the details, or the pictures in the wide column when there are no steps. */
export const Evidence = ({ run, report, test, attempts, specMedia, at, onAttempt }: EvidenceProps) => {
  const attempt = attempts[at]
  if (!attempt || isIdle(test, attempts)) {
    const why = whyNoAttempt(test, report)
    return (
      <div className="e2e-panels">
        <Cell id="e2e-facts" title="Attempts" size="grow">
          <Empty title={why.title}>{why.text}</Empty>
        </Cell>
        <Pictures run={run} media={specMedia} />
      </div>
    )
  }
  const several = attempts.length > 1
  const { comparisons, views, files } = splitMedia(attempt.media)
  const told = { run: report, test, attempts, specMedia }
  const said = [absentText(told), ...missedText(told, attempt)].filter(Boolean)
  const ids = tabIds(BASE, String(at))
  const seen = [...views, ...specMedia]
  const hasMedia = seen.length > 0
  const hasSteps = attempt.steps.length > 0
  const errors = attempt.errors.length > 0 ? <Errors attempt={attempt} /> : null
  const alone = !hasMedia || errorLines(attempt.errors) > WIDE_ERROR
  const media = <Pictures run={run} media={seen} />
  const facts = (
    <Cell
      id="e2e-facts"
      size="flow"
      reason="The details end level with the panels beside them."
      title={several ? 'Attempt details' : 'Details'}
    >
      <div className="e2e-facts">
        <KeyValueList items={factsOf(test, attempt, attempts)} />
        {files.map((f) => (
          <FileRow key={f.id} run={run} file={f} replay={replayHref(run, test.id, at)} />
        ))}
        {said.length > 0 ? <Note icon="info">{said.join(' ')}</Note> : null}
      </div>
    </Cell>
  )
  return (
    <>
      {several ? (
        <AttemptStrip
          label="Attempts of this test"
          base={BASE}
          value={String(at)}
          attempts={attempts.map(stripItem)}
          onChange={(v) => onAttempt(Number(v))}
        />
      ) : null}
      <div
        className="e2e-attempt fill-host"
        {...(several ? { role: 'tabpanel', id: ids.panel, 'aria-labelledby': ids.tab } : {})}
        key={at}
      >
        {comparisons.length > 0 ? (
          <Cell
            id="e2e-compare"
            title="Screenshot comparison"
            {...(comparisons.length > 1
              ? { size: 'l', meta: plural(comparisons.length, 'image') }
              : {
                  size: 'flow',
                  reason: 'The two images of a comparison stay whole, also one above the other on a phone.',
                })}
          >
            <div className="e2e-media">
              {comparisons.map((c) => (
                <Compared key={c.id} run={run} c={c} />
              ))}
            </div>
          </Cell>
        ) : null}
        {alone ? errors : null}
        {hasSteps ? (
          <div className="e2e-panels has-steps">
            <div className="e2e-side">
              {alone ? null : errors}
              <StepList attempt={attempt} />
            </div>
            <div className="e2e-side">
              {media}
              {facts}
            </div>
          </div>
        ) : errors && !alone ? (
          <div className="e2e-panels">
            <div className="e2e-side">
              {errors}
              {facts}
            </div>
            <div className="e2e-side">{media}</div>
          </div>
        ) : (
          <div className="e2e-panels">
            {facts}
            {media}
          </div>
        )}
      </div>
    </>
  )
}
