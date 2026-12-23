import type { RunView } from '../../model/types'
import { capped, StatusIcon } from '../../ui'
import { ActionDialog } from './ActionDialog'
import { runQuestion, type AskedRun, type RunAsk, type RunQuestion } from './runQuestion'
import type { GitHubActions } from './useGitHubActions'
import './actions.css'

export type RunConfirmProps = {
  ask: RunAsk | null
  run: AskedRun
  view?: RunView | undefined
  gh: Pick<GitHubActions, 'busy' | 'status' | 'run'>
  onClose: () => void
}

const NAMED = 5

const Failed = ({ jobs }: { jobs: RunQuestion['failed'] }) => {
  const { rows, hidden } = capped(jobs, NAMED)
  return rows.length === 0 ? null : (
    <ul className="gh-names">
      {rows.map(({ id, name }) => (
        <li key={id}>
          <StatusIcon status="completed" conclusion="failure" size={14} />
          {name}
        </li>
      ))}
      {hidden > 0 ? <li className="muted">{`and ${hidden} more`}</li> : null}
    </ul>
  )
}

/** Asks before a run is started again or cancelled; give the `view` of its newest attempt so that the question names what it touches. */
export const RunConfirm = ({ ask, run, view, gh, onClose }: RunConfirmProps) => {
  const q = runQuestion(ask ?? 'rerun', run, view)
  return (
    <ActionDialog
      open={ask !== null}
      title={q.title}
      confirm={q.confirm}
      keep={q.keep}
      busy={gh.busy}
      status={gh.status}
      onCancel={onClose}
      onConfirm={() => void gh.run(q.path, { repo: run.repo, run_id: run.id }, q.sent)}
    >
      <p>{q.happens}</p>
      <Failed jobs={q.failed} />
      <p className="muted">{`${q.stays} The audit log records who asked for it.`}</p>
    </ActionDialog>
  )
}
