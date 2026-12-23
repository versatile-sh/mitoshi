import type { ReactNode } from 'react'
import { place, replacePlace } from '../../app/address'
import { parseRoute, runHref } from '../../app/route'
import { atStep, besideAttempt, type ReplayFocus } from '../../app/replayFocus'
import { toProblem } from '../../lib/problem'
import {
  Cell,
  CodeBlock,
  Empty,
  ErrorState,
  LinkButton,
  Note,
  Page,
  Picker,
  Segmented,
  Skeleton,
} from '../../ui'
import { attemptLabel, attemptName, ms, placeOf, ranOn, titleOf, whyUnavailable } from '../e2e/derive'
import { mediaUrl, useE2EReport, useE2ETest } from '../e2e/e2eApi'
import '../e2e/e2e.css'
import { Waiting } from '../e2e/parts'
import type { E2EAttempt, E2EMedia } from '../e2e/types'
import type { RunRoute } from '../run/tabs'
import { recordingOf } from './entry'
import './replay.css'
import { useReplay, type ReplayKey } from './replayApi'
import { Viewer } from './Viewer'
import { closedText, opensElsewhere } from './words'

const OPENING: ReplayFocus = { step: 0 }
const NOBODY = -1

const nameOf = (attempts: readonly E2EAttempt[], i: number): string => {
  const a = attempts[i]
  if (!a) return ''
  return [ranOn(a, attempts), attemptName(a)].filter(Boolean).join(', ')
}

type AgainstProps = {
  attempts: readonly E2EAttempt[]
  others: readonly number[]
  against: number
  onPick: (other: number | null) => void
}

const Against = ({ attempts, others, against, onPick }: AgainstProps) => {
  const comparing = against !== NOBODY
  return (
    <Picker
      label="Compare with another attempt"
      trigger={comparing ? `Compared with ${nameOf(attempts, against).toLowerCase()}` : 'Compare with'}
      {...(comparing ? { triggerName: null } : {})}
      placement="end"
      value={String(against)}
      options={[
        ...others.flatMap((i) => {
          const a = attempts[i]
          return a
            ? [
                {
                  value: String(i),
                  text: `${nameOf(attempts, i)}, ${attemptLabel[a.status].toLowerCase()}`,
                },
              ]
            : []
        }),
        ...(comparing ? [{ value: String(NOBODY), text: 'Stop comparing', icon: 'x' as const }] : []),
      ]}
      onSelect={(v) => onPick(Number(v) === NOBODY ? null : Number(v))}
    />
  )
}

const Frame = ({ children }: { children: ReactNode }) => (
  <Cell title="Recording" size="fill">
    {children}
  </Cell>
)

type ClosedProps = {
  title: string
  text: string
  run: { repo: string; id: number; attempt: number }
  file?: E2EMedia
}

const Closed = ({ title, text, run, file }: ClosedProps) => (
  <Frame>
    <Empty title={title}>{text}</Empty>
    {file ? (
      <div className="replay-elsewhere is-file">
        <LinkButton href={mediaUrl(run, file)} icon="download" variant="secondary" download={file.name}>
          Download
        </LinkButton>
        {file.kind === 'trace' ? (
          <CodeBlock code="npx playwright show-trace trace.zip" label="command that opens the trace" />
        ) : null}
      </div>
    ) : null}
  </Frame>
)

type RecordingProps = {
  run: { repo: string; id: number; attempt: number }
  test: string
  attempts: readonly E2EAttempt[]
  at: number
  focus: ReplayFocus
  onFocus: (change: (now: ReplayFocus) => ReplayFocus) => void
}

const Recording = ({ run, test, attempts, at, focus, onFocus }: RecordingProps) => {
  const file = recordingOf(attempts[at])
  const against = focus.against !== undefined && focus.against !== at ? focus.against : NOBODY
  const second = recordingOf(attempts[against])
  const key: ReplayKey = { ...run, test, media: file?.id ?? '' }
  const otherKey: ReplayKey = { ...run, test, media: second?.id ?? '' }
  const replay = useReplay(key, !file?.available)
  const other = useReplay(otherKey, !second?.available)
  if (!file)
    return (
      <Closed
        title="This attempt has no recording"
        text="The report holds no trace and no recording for it. Another attempt may have one."
        run={run}
      />
    )
  if (!file.available)
    return <Closed title="The recording cannot be shown" text={whyUnavailable(file)} run={run} />
  if (replay.error && !replay.currentData && !replay.reading) {
    const { code, detail } = toProblem(replay.error)
    const closed = closedText(code, detail)
    return closed ? (
      <Closed {...closed} run={run} {...(opensElsewhere(code) ? { file } : {})} />
    ) : (
      <Frame>
        <ErrorState error={replay.error} onRetry={() => void replay.refetch()} />
      </Frame>
    )
  }
  if (!replay.currentData)
    return (
      <Cell title="Page" size="fill" body="list">
        <div className="e2e-wait">
          {replay.reading ? (
            <Note icon="clock">
              Fetching the recording of this attempt from its artifact. This page checks again by itself.
            </Note>
          ) : null}
          <Skeleton lines={8} />
        </div>
      </Cell>
    )
  return (
    <Viewer
      key={key.media}
      main={{ replay: replay.currentData, key, name: nameOf(attempts, at) }}
      other={
        second && other.currentData
          ? { replay: other.currentData, key: otherKey, name: nameOf(attempts, against) }
          : null
      }
      focus={focus}
      onFocus={onFocus}
    />
  )
}

/** The recording of one attempt of a test, step by step, in place of the run. Its address is that of the test in the Tests tab with the step added, so Back returns there. A change starts from the address as it stands, which may be ahead of the last render, and leaves an address alone that is no longer this replay. */
export const ReplayPage = ({ route }: { route: RunRoute }) => {
  const run = { repo: route.repo, id: route.id, attempt: route.attempt }
  const { replay: focus = OPENING, ...tests } = route.tests ?? {}
  const id = tests.test ?? ''
  const report = useE2EReport(run)
  const data = report.currentData
  const test = data?.runs.flatMap((r) => r.tests).find((t) => t.id === id)
  const canRead = data?.can_read_detail === true
  const detail = useE2ETest({ ...run, test: id }, !canRead || !test)
  const attempts = detail.currentData?.attempts ?? []
  const last = attempts.findLastIndex((a) => recordingOf(a))
  const at = tests.retry !== undefined && tests.retry < attempts.length ? tests.retry : Math.max(0, last)
  const attempt = attempts[at]
  const change = (next: (now: ReplayFocus) => ReplayFocus, retry = at) => {
    const now = parseRoute(place())
    if (now.name !== 'run' || now.tests?.test !== id || !now.tests.replay) return
    if ((now.tests.retry ?? at) !== at) return
    replacePlace(
      runHref(route, { tab: 'tests', tests: { ...now.tests, retry, replay: next(now.tests.replay) } }),
    )
  }
  const others = attempts.flatMap((a, i) => (i !== at && recordingOf(a)?.available ? [i] : []))
  const against = focus.against !== undefined && others.includes(focus.against) ? focus.against : NOBODY

  const body = () => {
    if (!data)
      return report.isError && !report.reading ? (
        <Frame>
          <ErrorState error={report.error} onRetry={() => void report.refetch()} />
        </Frame>
      ) : (
        <Cell title="Page" size="fill" body="list">
          <Waiting reading={report.reading} lines={8} />
        </Cell>
      )
    if (!test)
      return (
        <Closed
          title="This test is not in this run"
          text="It may have been renamed, or its report was not read."
          run={run}
        />
      )
    if (!canRead)
      return (
        <Closed
          title="You can see the result, not the recording"
          text="Recordings need the export permission. Ask an admin of this workspace for it."
          run={run}
        />
      )
    if (!detail.currentData)
      return detail.isError && !detail.reading ? (
        <Frame>
          <ErrorState error={detail.error} onRetry={() => void detail.refetch()} />
        </Frame>
      ) : (
        <Cell title="Page" size="fill" body="list">
          <Waiting reading={detail.reading} lines={8} />
        </Cell>
      )
    return <Recording run={run} test={id} attempts={attempts} at={at} focus={focus} onFocus={change} />
  }

  const sub = [
    ...(test ? placeOf(test) : []),
    ...(attempt
      ? [
          `${attemptLabel[attempt.status]}${attempt.duration_ms === null ? '' : ` in ${ms(attempt.duration_ms)}`}`,
        ]
      : []),
  ]
  return (
    <Page
      title={test ? titleOf(test) : 'Replay'}
      subtitle={sub.join(' · ') || undefined}
      width="full"
      className="replay-screen"
      actions={
        <>
          {others.length > 0 ? (
            <Against
              attempts={attempts}
              others={others}
              against={against}
              onPick={(other) => change((f) => besideAttempt(f, other))}
            />
          ) : null}
          <LinkButton
            href={runHref(route, {
              tab: 'tests',
              tests: { ...tests, ...(attempts.length > 0 ? { retry: at } : {}) },
            })}
            icon="arrow-left"
            variant="secondary"
          >
            Back to test
          </LinkButton>
        </>
      }
      views={
        attempts.length > 1 ? (
          <Segmented
            label="Attempt"
            value={String(at)}
            options={attempts.map((_, i) => ({ value: String(i), label: nameOf(attempts, i) }))}
            onChange={(v) => {
              change((f) => atStep(besideAttempt(f, null), 0, f.before === true), Number(v))
            }}
          />
        ) : undefined
      }
    >
      {body()}
    </Page>
  )
}
