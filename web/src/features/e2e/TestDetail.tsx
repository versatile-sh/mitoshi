import { useLayoutEffect, type ReactNode } from 'react'
import { useRunQuery, type RunKey } from '../../api/api'
import { go } from '../../app/navigate'
import { href } from '../../app/route'
import { plural } from '../../lib/format'
import {
  Badge,
  Button,
  Cell,
  CopyButton,
  Empty,
  ErrorState,
  isModalOpen,
  Kbd,
  LinkButton,
  RouteLink,
} from '../../ui'
import {
  attemptOutcome,
  failureStep,
  headForAI,
  outcomeLabel,
  outcomeTone,
  placeOf,
  testForAI,
  titleOf,
} from './derive'
import { ExtensionLinks } from '../extensions/ExtensionLinks'
import { runValues } from '../extensions/read'
import { useE2ETest, useE2eHistoryQuery } from './e2eApi'
import { recordingOf, replayHref } from '../replay/entry'
import { Evidence } from './Evidence'
import { IssueMenu } from './IssueMenu'
import { OutcomeIcon, TestMarks, Waiting } from './parts'
import { quarantineTarget } from '../flaky/quarantine'
import { QuarantineButton } from '../flaky/Quarantining'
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
      label="Copy for AI"
      disabled={!detail}
    />
  )
}

type Among = { among: Pick<E2ERun, 'tests' | 'failure_groups'> }

type HeadProps = Pick<Shown, 'run' | 'test'> &
  Among & { back: string; link: (id: string) => string; tools: ReactNode }

const Head = ({ run, among, test: t, back, link, tools }: HeadProps) => {
  const step = failureStep(among.tests, among.failure_groups, t.id)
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
          <ExtensionLinks on="test" values={{ ...runValues(run), test: titleOf(t), file: t.spec }} />
          {tools}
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
        <span className="e2e-title-name">
          <OutcomeIcon outcome={t.outcome} size={20} />
          <h2 className="e2e-title">{titleOf(t)}</h2>
        </span>
        <Badge tone={outcomeTone[t.outcome]}>{outcomeLabel[t.outcome]}</Badge>
        <TestMarks test={t} />
      </div>
      <p className="e2e-sub muted">{placeOf(t).join(' · ')}</p>
    </header>
  )
}

/** `report` is the tool of the test, and `among` has the tests whose failures the keys step through. */
export type TestDetailProps = Shown &
  Among & {
    canRead: boolean
    jira: JiraProject | null
    retry: number | undefined
    back: string
    link: (id: string) => string
    onAttempt: (i: number) => void
  }

/** One test of a run: its attempts, and for the one on screen the error with its code, what a browser showed, the steps and the files. */
export const TestDetail = ({
  run,
  report,
  among,
  test,
  canRead,
  jira,
  retry,
  back,
  link,
  onAttempt,
}: TestDetailProps) => {
  const { currentData, isError, reading, error, refetch } = useE2ETest({ ...run, test: test.id }, !canRead)
  const attempts = currentData?.attempts ?? []
  const at = retry !== undefined && retry < attempts.length ? retry : openingAttempt(attempts)
  const unread = isError && !currentData && !reading
  const replay = recordingOf(attempts[at])?.available ? (
    <LinkButton href={replayHref(run, test.id, at)} icon="play" variant="secondary">
      Replay
    </LinkButton>
  ) : null
  const tools =
    test.outcome === 'failed' || test.outcome === 'flaky' ? (
      <div className="e2e-head-actions">
        {canRead ? <CopyForAI run={run} report={report} test={test} detail={currentData} /> : null}
        <IssueMenu
          run={run}
          test={test}
          attempts={attempts}
          jira={jira}
          evidence={!canRead ? 'closed' : currentData ? 'read' : unread ? 'unread' : 'waiting'}
        />
        <QuarantineButton target={quarantineTarget(run.repo, test)} held={test.quarantine} />
      </div>
    ) : null
  return (
    <div className="pane pane-tests fill-host" key={test.id}>
      <span className="visually-hidden" role="status">
        {stackName(report.framework)} test {titleOf(test)}, {outcomeLabel[test.outcome].toLowerCase()}
      </span>
      <Head
        run={run}
        among={among}
        test={test}
        back={back}
        link={link}
        tools={
          <>
            {replay}
            {tools}
          </>
        }
      />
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
  )
}
