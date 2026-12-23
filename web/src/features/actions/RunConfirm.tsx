import type { Run } from '../../model/types'
import { Button, Dialog, DialogActions } from '../../ui'
import { ConfirmView } from './ActionDialog'
import type { ActionPath } from './types'
import type { GitHubActions } from './useGitHubActions'
import './actions.css'

/** A change of a run that is asked about before it is sent. */
export type RunAsk = 'rerun' | 'rerun-failed' | 'cancel'

type Question = {
  ask: RunAsk
  title: string
  confirm: string
  keep?: string
  path: ActionPath
  done: string
  says: (run: string) => string
}

const QUESTIONS: Question[] = [
  {
    ask: 'rerun',
    title: 'Run all jobs again?',
    confirm: 'Run again',
    path: 'github/runs/rerun',
    done: 'Asked GitHub to run it again. The new attempt will appear here.',
    says: (run) =>
      `Start a new attempt of every job of ${run}. It uses runner minutes and is recorded in the audit log.`,
  },
  {
    ask: 'rerun-failed',
    title: 'Run the failed jobs again?',
    confirm: 'Run again',
    path: 'github/runs/rerun-failed',
    done: 'Asked GitHub to run the failed jobs again. The new attempt will appear here.',
    says: (run) =>
      `Start a new attempt of the failed jobs of ${run} and the jobs that depend on them. It is recorded in the audit log.`,
  },
  {
    ask: 'cancel',
    title: 'Cancel this run?',
    confirm: 'Cancel run',
    keep: 'Keep it running',
    path: 'github/runs/cancel',
    done: 'Asked GitHub to cancel the run.',
    says: (run) => `Stop ${run}. Jobs in progress are interrupted. It is recorded in the audit log.`,
  },
]

export type RunConfirmProps = {
  ask: RunAsk | null
  run: Pick<Run, 'repo' | 'id' | 'workflow'>
  gh: Pick<GitHubActions, 'busy' | 'status' | 'run'>
  stays?: boolean
  onClose: () => void
}

/** Asks before a run is started again or cancelled and sends it. It closes once GitHub took it; with `stays` it shows the answer first, for a place with no room for a note. */
export const RunConfirm = ({ ask, run, gh, stays = false, onClose }: RunConfirmProps) => {
  const { status, busy } = gh
  const answer = stays && status && status.kind !== 'error' ? status : null
  const send = async ({ path, done }: Question): Promise<void> => {
    if ((await gh.run(path, { repo: run.repo, run_id: run.id }, done)) && !stays) onClose()
  }
  return QUESTIONS.map((q) => (
    <Dialog key={q.ask} open={ask === q.ask} onClose={onClose} title={q.title}>
      {answer ? (
        <div className="gh-confirm">
          <p role="status">{answer.message}</p>
          <DialogActions>
            <Button variant="primary" autoFocus onClick={onClose}>
              Close
            </Button>
          </DialogActions>
        </div>
      ) : (
        <ConfirmView
          confirm={q.confirm}
          {...(q.keep ? { keep: q.keep } : {})}
          busy={busy}
          error={status?.kind === 'error' ? status.message : null}
          onCancel={onClose}
          onConfirm={() => void send(q)}
        >
          <p>{q.says(`run #${run.id} of ${run.workflow}`)}</p>
        </ConfirmView>
      )}
    </Dialog>
  ))
}
