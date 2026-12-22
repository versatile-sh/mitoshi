import { useLayoutEffect, type ReactNode } from 'react'
import { useRunQuery, type RunKey } from '../../api/api'
import { go } from '../../app/navigate'
import { href } from '../../app/route'
import {
  Button,
  Cell,
  CopyButton,
  Empty,
  ErrorState,
  isModalOpen,
  LinkButton,
  RouteLink,
  Tooltip,
} from '../../ui'
import { attemptOutcome, failureStep, headForAI, outcomeLabel, placeOf, testForAI, titleOf } from './derive'
import { isGone, useE2ETest, useE2eHistoryQuery } from './e2eApi'
import { recordingOf, replayHref } from '../replay/entry'
import { Evidence } from './Evidence'
import './opened.css'
import { OutcomeIcon, TestMarks, Waiting } from './parts'
import { TestMenu } from './TestMenu'
import { TestPast } from './TestPast'
import type { E2EAttempt, E2ERun, E2ETest, E2ETestDetail, JiraProject } from './types'
import { stackName } from './stacks'

const isTyping = (t: EventTarget | null): boolean =>
  t instanceof HTMLElement && (t.isContentEditable || ['INPUT', 'TEXTAREA', 'SELECT'].includes(t.tagName))

/** Goes to the next failure with `j` and to the previous one with `k`, unless the reader is typing or a dialog is open. */
const useFailureKeys = (prev: string | null, next: string | null): void => {
  useLayoutEffect(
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

type Shown = { run: RunKey; report: E2ERun; test: E2ETest }

const CopyForAI = ({ run, report, test, detail }: Shown & { detail: E2ETestDetail | undefined }) => {
  const facts = useRunQuery(run).currentData?.run ?? run
  const past = useE2eHistoryQuery({ repo: run.repo, test: test.id }).currentData
  return (
    <CopyButton
      text={() =>
        [
          headForAI(1, [report], facts, location.href),
          testForAI(test, { ...detail, first_failing: past?.first_failing ?? null }),
        ].join('\n\n---\n\n')
      }
      subject="this test for AI"
      label={null}
      disabled={!detail}
    />
  )
}

type Among = { among: readonly E2ETest[] }

type StepProps = Among & { id: string; link: (id: string) => string }

const Turn = ({
  to,
  icon,
  name,
  keys,
}: {
  to: string | null
  icon: 'arrow-up' | 'arrow-down'
  name: string
  keys: string
}) => (
  <Tooltip title={name} description={`Key ${keys}`} placement="below">
    {({ onPointerEnter, onPointerLeave }) => (
      <span onPointerEnter={onPointerEnter} onPointerLeave={onPointerLeave}>
        <Button
          variant="ghost"
          icon={icon}
          aria-label={name}
          aria-keyshortcuts={keys}
          disabled={!to}
          onClick={() => to && go(to)}
        />
      </span>
    )}
  </Tooltip>
)

const FailureSteps = ({ among, id, link }: StepProps) => {
  const step = failureStep(among, id)
  const prev = step.prev ? link(step.prev) : null
  const next = step.next ? link(step.next) : null
  useFailureKeys(prev, next)
  if (step.total < 2) return null
  return (
    <span className="e2e-one-steps" role="group" aria-label="Failures of this run">
      {step.at ? (
        <span className="muted mono">
          <span className="visually-hidden">Failure </span>
          {step.at} of {step.total}
        </span>
      ) : null}
      <Turn to={prev} icon="arrow-up" name="Previous failure" keys="k" />
      <Turn to={next} icon="arrow-down" name="Next failure" keys="j" />
    </span>
  )
}

type HeadProps = Pick<Shown, 'run' | 'test'> & { tools: ReactNode }

const Head = ({ run, test: t, tools }: HeadProps) => (
  <header className="e2e-one-head">
    <div className="e2e-one-top">
      <span className="e2e-one-icon">
        <OutcomeIcon outcome={t.outcome} />
      </span>
      <div className="e2e-one-name">
        <h2 className="e2e-title">{titleOf(t)}</h2>
        <span className="e2e-signs is-wrapping">
          <TestMarks test={t} />
        </span>
      </div>
      <div className="e2e-one-tools">{tools}</div>
    </div>
    <p className="e2e-sub muted">{placeOf(t).join(' · ')}</p>
    <TestPast run={run} test={t} />
  </header>
)

/** `report` is the tool of the test, `among` has the tests of the list in its order, whose failures the keys step through, and `onClose` is there where the test covers the list. */
export type TestDetailProps = Shown &
  Among & {
    canRead: boolean
    jira: JiraProject | null
    retry: number | undefined
    link: (id: string) => string
    onAttempt: (i: number) => void
    onClose?: (() => void) | undefined
  }

/** One test of a run, beside the list it is in: since when it fails, its attempts, and for the one on screen the error with its code, what a browser showed, the steps and the files. */
export const TestDetail = ({
  run,
  report,
  among,
  test,
  canRead,
  jira,
  retry,
  link,
  onAttempt,
  onClose,
}: TestDetailProps) => {
  const { currentData, isError, reading, error, refetch } = useE2ETest({ ...run, test: test.id }, !canRead)
  const attempts = currentData?.attempts ?? []
  const at = retry !== undefined && retry < attempts.length ? retry : openingAttempt(attempts)
  const unread = isError && !currentData && !reading
  const broke = test.outcome === 'failed' || test.outcome === 'flaky'
  return (
    <div className="e2e-one" key={test.id}>
      <span className="visually-hidden" role="status">
        {stackName(report.framework)} test {titleOf(test)}, {outcomeLabel[test.outcome].toLowerCase()}
      </span>
      <Head
        run={run}
        test={test}
        tools={
          <>
            <FailureSteps among={among} id={test.id} link={link} />
            {recordingOf(attempts[at])?.available ? (
              <LinkButton href={replayHref(run, test.id, at)} icon="play" variant="secondary">
                Replay
              </LinkButton>
            ) : null}
            {broke && canRead ? (
              <CopyForAI run={run} report={report} test={test} detail={currentData} />
            ) : null}
            <TestMenu
              run={run}
              test={test}
              attempts={attempts}
              jira={jira}
              evidence={!canRead ? 'closed' : currentData ? 'read' : unread ? 'unread' : 'waiting'}
            />
            {onClose ? (
              <Button variant="ghost" icon="x" aria-label="Close the test" onClick={onClose} />
            ) : null}
          </>
        }
      />
      <div className="e2e-one-body">
        {!canRead ? (
          <Cell id="e2e-facts" title="Details are not open to you" size="grow">
            <Empty title="You can see the result, not the evidence">
              Errors, steps, screenshots and traces need the export permission. Ask an admin of this workspace
              for it.{' '}
              <RouteLink to={href({ name: 'e2e', repo: run.repo, test: test.id })}>
                Open the test history
              </RouteLink>
            </Empty>
          </Cell>
        ) : unread && isGone(error) ? (
          <Cell id="e2e-facts" title="Details" size="grow">
            <Empty title="No details are stored for this test">
              Its result is in the report of this run. The error, the steps and the pictures of its attempts
              were not kept.
            </Empty>
          </Cell>
        ) : unread ? (
          <Cell id="e2e-facts" title="Attempts" size="grow">
            <ErrorState error={error} onRetry={() => void refetch()} />
          </Cell>
        ) : !currentData ? (
          <Cell title="Attempts" size="grow" body="list">
            <Waiting reading={reading} lines={8} />
          </Cell>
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
    </div>
  )
}
