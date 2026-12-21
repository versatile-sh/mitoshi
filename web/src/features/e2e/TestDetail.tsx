import { useEffect, type ReactNode } from 'react'
import type { RunKey } from '../../api/api'
import { go } from '../../app/navigate'
import { href } from '../../app/route'
import { dateTime, plural } from '../../lib/format'
import { parseAnsi } from '../../lib/ansi'
import { useHighlighter } from '../../lib/highlight'
import { SyntaxText } from '../../ui/SyntaxText'
import {
  AttemptStrip,
  Badge,
  Button,
  Cell,
  CodeBlock,
  CopyButton,
  Empty,
  ErrorState,
  Icon,
  ImageCompare,
  isModalOpen,
  Kbd,
  KeyValueList,
  LinkButton,
  MediaViewer,
  Note,
  RouteLink,
  Tooltip,
  tabIds,
  type AttemptItem,
  type CompareImage,
  type KeyValueItem,
  type MediaItem,
} from '../../ui'
import {
  attemptLabel,
  attemptOutcome,
  failureStep,
  frameworkLabel,
  ms,
  outcomeLabel,
  outcomeTone,
  splitMedia,
  suiteOf,
  titleOf,
  whyUnavailable,
  type Comparison,
} from './derive'
import { mediaUrl, useE2ETest } from './e2eApi'
import { fullReportFor, Missing, OutcomeIcon, outcomeIcon, TermText, TestMarks, Waiting } from './parts'
import type { E2EAttempt, E2EError, E2EMedia, E2ERun, E2EStep, E2ETest } from './types'

const BASE = 'attempt'
const TRACE_COMMAND = 'npx playwright show-trace'

const isTyping = (t: EventTarget | null): boolean =>
  t instanceof HTMLElement && (t.isContentEditable || ['INPUT', 'TEXTAREA', 'SELECT'].includes(t.tagName))

/** Goes to the next failure with `j` and to the previous one with `k`, unless the reader is typing or a dialog is open. */
const useFailureKeys = (prev: string | null, next: string | null): void => {
  useEffect(
    function stepFailures() {
      const onKey = (e: KeyboardEvent) => {
        if (e.metaKey || e.ctrlKey || e.altKey || isTyping(e.target) || isModalOpen()) return
        const to = e.key === 'j' ? next : e.key === 'k' ? prev : null
        if (!to) return
        e.preventDefault()
        go(to)
      }
      addEventListener('keydown', onKey)
      return () => removeEventListener('keydown', onKey)
    },
    [prev, next],
  )
}

/** The attempt a test opens on: its last failure, else the last one. */
export const openingAttempt = (attempts: readonly E2EAttempt[]): number => {
  const failed = attempts.findLastIndex((a) => attemptOutcome[a.status] === 'failed')
  return failed === -1 ? Math.max(0, attempts.length - 1) : failed
}

const Snippet = ({ error }: { error: E2EError }) => {
  const highlighter = useHighlighter()
  const lang = highlighter?.languageOf(error.file) ?? null
  const lines = parseAnsi(error.snippet)
    .map((r) => r.text)
    .join('')
    .split('\n')
  return (
    <pre className="e2e-frame mono" tabIndex={0} aria-label={`Code around ${error.file}:${error.line}`}>
      {lines.map((line, i) => (
        <span
          key={i}
          className={line.trimStart().startsWith('>') ? 'e2e-frame-line is-hit' : 'e2e-frame-line'}
        >
          <SyntaxText text={line} lang={lang} highlighter={highlighter} />
          {'\n'}
        </span>
      ))}
    </pre>
  )
}

const ErrorBlock = ({ error }: { error: E2EError }) => (
  <article className="e2e-error">
    <div className="e2e-error-head">
      <span className="mono muted clip">
        {error.file ? `${error.file}${error.line ? `:${error.line}` : ''}` : 'Error'}
      </span>
      <CopyButton text={[error.message, error.stack].filter(Boolean).join('\n\n')} subject="error" />
    </div>
    <p className="e2e-message mono">
      <TermText>{error.message}</TermText>
    </p>
    {error.snippet ? <Snippet error={error} /> : null}
    {error.stack ? (
      <details className="e2e-stack">
        <summary>
          <Icon name="chevron" size={14} /> Stack trace
        </summary>
        <pre className="mono" tabIndex={0} aria-label="Stack trace">
          <TermText>{error.stack}</TermText>
        </pre>
      </details>
    ) : null}
  </article>
)

const StepRow = ({ step: s, longest }: { step: E2EStep; longest: number }) => (
  <li
    className={`e2e-step${s.failed ? ' is-failed' : ''}`}
    style={{ ['--depth' as string]: Math.min(6, s.depth) }}
  >
    <span className="e2e-step-name">
      {s.failed ? (
        <span className="status-icon tone-danger" role="img" aria-label="Failed">
          <Icon name="x" size={14} />
        </span>
      ) : (
        <span className="e2e-step-dot" aria-hidden />
      )}
      <Tooltip title={<span className="e2e-tip-text">{s.error ? `${s.title}. ${s.error}` : s.title}</span>}>
        {(bind) => (
          <span className="clip" tabIndex={0} {...bind}>
            {s.title}
          </span>
        )}
      </Tooltip>
    </span>
    <span className="e2e-step-bar" aria-hidden>
      <span style={{ inlineSize: `${(100 * s.duration_ms) / longest}%` }} />
    </span>
    <span className="mono e2e-step-time">{ms(s.duration_ms)}</span>
    <span className="mono muted e2e-step-at">{s.offset_ms === null ? '' : `at ${ms(s.offset_ms)}`}</span>
  </li>
)

const Steps = ({ attempt, run }: { attempt: E2EAttempt; run: E2ERun }) => {
  if (attempt.steps.length === 0)
    return (
      <Empty title={run.unavailable.includes('steps') ? 'Steps are not available' : 'No step was recorded'}>
        {run.unavailable.includes('steps') ? fullReportFor(run) : 'The attempt ended before its first step.'}
      </Empty>
    )
  const longest = Math.max(1, ...attempt.steps.map((s) => s.duration_ms))
  return (
    <>
      <ol className="e2e-steps">
        {attempt.steps.map((s, i) => (
          <StepRow key={i} step={s} longest={longest} />
        ))}
      </ol>
      {attempt.steps_cut > 0 ? (
        <Note icon="info">{plural(attempt.steps_cut, 'more step')} were left out.</Note>
      ) : null}
    </>
  )
}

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

const FileRow = ({ run, file }: { run: RunKey; file: E2EMedia }) => {
  const trace = file.kind === 'trace'
  if (!file.available)
    return (
      <Note icon="info">
        {trace ? 'Trace' : file.name}: {whyUnavailable(file)}
      </Note>
    )
  return (
    <div className="e2e-file">
      <div className="e2e-file-head">
        <span className="clip">{trace ? `Trace ${file.name}` : file.name}</span>
        <LinkButton href={mediaUrl(run, file)} icon="download" variant="secondary" download={file.name}>
          Download
        </LinkButton>
      </div>
      {trace ? (
        <CodeBlock code={`${TRACE_COMMAND} ${file.name}`} label="command that opens the trace" />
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

const factsOf = (t: E2ETest, a: E2EAttempt | undefined, run: E2ERun): KeyValueItem[] => {
  const how = fullReportFor(run)
  const shard = a?.shard || t.shards[0]
  return [
    { key: 'Spec', value: <span className="mono e2e-wrap">{`${t.spec}${t.line ? `:${t.line}` : ''}`}</span> },
    { key: 'Project', value: t.project || <Missing how={how} /> },
    {
      key: 'Started',
      value: a?.started_at ? dateTime(Date.parse(a.started_at)) : <Missing how={how} />,
    },
    { key: 'Time', value: a?.duration_ms == null ? <Missing how={how} /> : ms(a.duration_ms) },
    { key: 'Worker', value: a?.worker == null ? <Missing how={how} /> : String(a.worker) },
    { key: 'Shard', value: shard ? String(shard) : 'Not sharded' },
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

const stripItem = (a: E2EAttempt, i: number): AttemptItem => {
  const outcome = attemptOutcome[a.status]
  return {
    value: String(i),
    label: a.repeat > 0 ? `Repeat ${a.repeat}, attempt ${a.retry + 1}` : `Attempt ${a.retry + 1}`,
    detail: `${attemptLabel[a.status]}${a.duration_ms === null ? '' : `, ${ms(a.duration_ms)}`}`,
    icon: a.status === 'timed_out' ? 'clock' : outcomeIcon[outcome],
    tone: outcomeTone[outcome],
  }
}

type HeadProps = {
  run: RunKey
  report: E2ERun
  test: E2ETest
  back: string
  link: (id: string) => string
}

const Head = ({ run, report, test: t, back, link }: HeadProps) => {
  const step = failureStep(report.tests, report.failure_groups, t.id)
  const prev = step.prev ? link(step.prev) : null
  const next = step.next ? link(step.next) : null
  useFailureKeys(prev, next)
  return (
    <header className="e2e-head">
      <div className="e2e-head-bar">
        <div className="e2e-head-actions">
          <LinkButton href={back} icon="arrow-left">
            All tests
          </LinkButton>
          <LinkButton href={href({ name: 'e2e', repo: run.repo, test: t.id })} icon="clock">
            Test history
          </LinkButton>
        </div>
        {step.total > 0 ? (
          <div className="e2e-head-actions" role="group" aria-label="Failures of this run">
            <span className="muted">
              {step.at ? `Failure ${step.at} of ${step.total}` : plural(step.total, 'failure')}
            </span>
            <Button
              variant="secondary"
              icon="arrow-up"
              disabled={!prev}
              aria-keyshortcuts="k"
              onClick={() => prev && go(prev)}
            >
              Previous <Kbd>k</Kbd>
            </Button>
            <Button
              variant="secondary"
              icon="arrow-down"
              disabled={!next}
              aria-keyshortcuts="j"
              onClick={() => next && go(next)}
            >
              Next <Kbd>j</Kbd>
            </Button>
          </div>
        ) : null}
      </div>
      <div className="e2e-title-row">
        <OutcomeIcon outcome={t.outcome} size={20} />
        <h2 className="e2e-title">{titleOf(t)}</h2>
        <Badge tone={outcomeTone[t.outcome]}>{outcomeLabel[t.outcome]}</Badge>
        <TestMarks test={t} />
      </div>
      <p className="e2e-sub muted">{[suiteOf(t), t.spec, t.project].filter(Boolean).join(' · ')}</p>
    </header>
  )
}

const Row = ({ children }: { children: ReactNode }) => <div className="fill-grid e2e-row">{children}</div>

const whyNoAttempt = (test: E2ETest, report: E2ERun): { title: string; text: string } => {
  if (test.outcome === 'not_run')
    return {
      title: 'This test was planned but never ran',
      text: 'The run stopped before it: a failure limit, a timeout or a shard that ended early.',
    }
  if (test.outcome === 'skipped')
    return {
      title: 'This test was skipped',
      text: 'The report marks it as skipped, so there is no attempt to show.',
    }
  return { title: 'No attempt was reported', text: fullReportFor(report) }
}

type EvidenceProps = {
  run: RunKey
  report: E2ERun
  test: E2ETest
  attempts: E2EAttempt[]
  specMedia: E2EMedia[]
  at: number
  onAttempt: (i: number) => void
}

/** The attempts of a test and the one on screen in rows of two panels: the error beside what the browser showed, then the steps and the details. */
export const Evidence = ({ run, report, test, attempts, specMedia, at, onAttempt }: EvidenceProps) => {
  const attempt = attempts[at]
  if (!attempt) {
    const why = whyNoAttempt(test, report)
    return (
      <Row>
        <Cell id="e2e-facts" title="Attempts" size="fill">
          <Empty title={why.title}>{why.text}</Empty>
        </Cell>
      </Row>
    )
  }
  const { comparisons, views, files } = splitMedia(attempt.media)
  const items = viewerItems(run, [...views, ...specMedia])
  const ids = tabIds(BASE, String(at))
  const lacksMedia = report.unavailable.includes('media')
  const hasError = attempt.errors.length > 0
  const hasMedia = items.length > 0 || (hasError && !lacksMedia && comparisons.length === 0)
  const errors = (
    <Cell
      id="e2e-error"
      size="l"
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
  const media = (
    <Cell id="e2e-media" size="l" title="Screenshots and video">
      {items.length > 0 ? (
        <MediaViewer label="Screenshots and video" items={items} />
      ) : (
        <Empty title="This attempt kept no screenshot or video">
          Set the screenshot and video options of the test tool to keep them on a failure.
        </Empty>
      )}
    </Cell>
  )
  const steps = (
    <Cell
      id="e2e-steps"
      size="fill"
      body="list"
      title="Steps"
      {...(attempt.steps.length ? { meta: plural(attempt.steps.length, 'step') } : {})}
      info="The steps of this attempt in order, with the time each one took and when it began. A nested step is part of the one above it."
    >
      <Steps attempt={attempt} run={report} />
    </Cell>
  )
  const facts = (
    <Cell id="e2e-facts" size={hasError === hasMedia ? 'fill' : 'l'} title="Attempt details">
      <div className="e2e-facts">
        <KeyValueList items={factsOf(test, attempt, report)} />
        {files.map((f) => (
          <FileRow key={f.id} run={run} file={f} />
        ))}
        {lacksMedia ? <Note icon="info">Screenshots, video and trace: {fullReportFor(report)}</Note> : null}
      </div>
    </Cell>
  )
  return (
    <>
      <AttemptStrip
        label="Attempts of this test"
        base={BASE}
        value={String(at)}
        attempts={attempts.map(stripItem)}
        onChange={(v) => onAttempt(Number(v))}
      />
      <div
        className="e2e-attempt fill-host"
        role="tabpanel"
        id={ids.panel}
        aria-labelledby={ids.tab}
        key={at}
      >
        {comparisons.length > 0 ? (
          <Cell
            id="e2e-compare"
            size="l"
            title="Screenshot comparison"
            {...(comparisons.length > 1 ? { meta: plural(comparisons.length, 'image') } : {})}
          >
            <div className="e2e-media">
              {comparisons.map((c) => (
                <Compared key={c.id} run={run} c={c} />
              ))}
            </div>
          </Cell>
        ) : null}
        {hasError && hasMedia ? (
          <Row>
            {errors}
            {media}
          </Row>
        ) : hasError || hasMedia ? (
          <Row>
            {hasError ? errors : media}
            {facts}
          </Row>
        ) : null}
        <Row>
          {steps}
          {hasError === hasMedia ? facts : null}
        </Row>
      </div>
    </>
  )
}

export type TestDetailProps = {
  run: RunKey
  report: E2ERun
  test: E2ETest
  canRead: boolean
  retry: number | undefined
  back: string
  link: (id: string) => string
  onAttempt: (i: number) => void
}

/** One test of a run: its attempts, and for the one on screen the error with its code, what the browser showed, the steps and the files. */
export const TestDetail = ({ run, report, test, canRead, retry, back, link, onAttempt }: TestDetailProps) => {
  const { currentData, isError, reading, error, refetch } = useE2ETest({ ...run, test: test.id }, !canRead)
  const attempts = currentData?.attempts ?? []
  const at = retry !== undefined && retry < attempts.length ? retry : openingAttempt(attempts)
  return (
    <div className="pane pane-tests fill-host" key={test.id}>
      <span className="visually-hidden" role="status">
        {frameworkLabel[report.framework]} test {titleOf(test)}, {outcomeLabel[test.outcome].toLowerCase()}
      </span>
      <Head run={run} report={report} test={test} back={back} link={link} />
      {!canRead ? (
        <Row>
          <Cell id="e2e-facts" title="Details are not open to you" size="fill">
            <Empty title="You can see the result, not the evidence">
              Errors, steps, screenshots and traces need the export permission. Ask an admin of this workspace
              for it.{' '}
              <RouteLink to={href({ name: 'e2e', repo: run.repo, test: test.id })}>
                Open the test history
              </RouteLink>
            </Empty>
          </Cell>
        </Row>
      ) : isError && !currentData && !reading ? (
        <Row>
          <Cell id="e2e-facts" title="Attempts" size="fill">
            <ErrorState error={error} onRetry={() => void refetch()} />
          </Cell>
        </Row>
      ) : !currentData ? (
        <Row>
          <Cell title="Attempts" size="fill" body="list">
            <Waiting reading={reading} lines={8} />
          </Cell>
        </Row>
      ) : (
        <Evidence
          run={run}
          report={report}
          test={test}
          attempts={attempts}
          specMedia={currentData.spec_media}
          at={at}
          onAttempt={onAttempt}
        />
      )}
    </div>
  )
}
