import { useState } from 'react'
import { ActionDialog } from '../actions/ActionDialog'
import { failureMessage } from '../actions/derive'
import { RunConfirm, type RunAsk } from '../actions/RunConfirm'
import { useGitHubActions } from '../actions/useGitHubActions'
import { useUnquarantineMutation } from '../flaky/api'
import { QuarantineDialog } from '../flaky/Quarantining'
import { quarantineTarget } from '../flaky/quarantine'
import type { Quarantine } from '../flaky/types'
import type { RunFacts, TestFacts } from './held'

/** What a menu asks about before it changes something. */
export type Question =
  | { about: 'run'; ask: RunAsk; run: RunFacts }
  | { about: 'quarantine'; repo: string; test: TestFacts }
  | { about: 'lift'; repo: string; held: Quarantine }

type OfRun = { ask: RunAsk; run: RunFacts }

const RunQuestion = ({ ask, run }: OfRun) => {
  const gh = useGitHubActions(run.repo)
  const [open, setOpen] = useState(true)
  return <RunConfirm stays ask={open ? ask : null} run={run} gh={gh} onClose={() => setOpen(false)} />
}

const LiftQuestion = ({ repo, held }: { repo: string; held: Quarantine }) => {
  const [lift, { isLoading, error }] = useUnquarantineMutation()
  const [open, setOpen] = useState(true)
  const close = (): void => setOpen(false)
  return (
    <ActionDialog
      open={open}
      title="Lift the quarantine?"
      confirm="Lift quarantine"
      busy={isLoading}
      error={error ? failureMessage(error) : null}
      onCancel={close}
      onConfirm={() => {
        void lift({ repo, suite: held.suite, name: held.name })
          .unwrap()
          .then(close, () => undefined)
      }}
    >
      <p>
        A failure of <span className="mono">{held.name}</span> in <span className="mono">{repo}</span> counts
        again: it can turn a verdict, a commit status or an alert red.
      </p>
    </ActionDialog>
  )
}

const SetAside = ({ repo, test }: { repo: string; test: TestFacts }) => {
  const [open, setOpen] = useState(true)
  return open ? (
    <QuarantineDialog target={quarantineTarget(repo, test)} onClose={() => setOpen(false)} />
  ) : null
}

/** The confirmation of what was chosen in a menu; each question is mounted anew, already open. */
export const QuestionDialog = ({ question: q }: { question: Question }) => {
  if (q.about === 'run') return <RunQuestion ask={q.ask} run={q.run} />
  return q.about === 'lift' ? (
    <LiftQuestion repo={q.repo} held={q.held} />
  ) : (
    <SetAside repo={q.repo} test={q.test} />
  )
}
