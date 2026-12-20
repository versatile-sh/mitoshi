import { useState } from 'react'
import { isFailedConclusion } from '../../model/conclusion'
import type { Run } from '../../model/types'
import { Button, Field, Icon, Menu, MenuItem, Picker, Popover, Textarea, TextField, Tip } from '../../ui'
import { ActionDialog, ActionNote } from './ActionDialog'
import { parseInputs, validRef, workflowFile, type Gate } from './derive'
import { useGitHubActions } from './useGitHubActions'
import './actions.css'

export type RunDialog = 'rerun' | 'rerun-failed' | 'cancel' | 'dispatch'

export type RunButtonsProps = { run: Run; gate: Gate; onOpen: (d: RunDialog) => void }

const RERUN_OPTIONS = [
  { value: 'rerun', text: 'Rerun all jobs' },
  { value: 'rerun-failed', text: 'Rerun failed jobs' },
]

const isRunDialog = (v: string): v is RunDialog => v === 'rerun' || v === 'rerun-failed'

export type RunMenuItemsProps = RunButtonsProps & { close: () => void }

/** The run actions kept out of the header row as menu items: Cancel run while it runs and Run workflow when the run names its file; greyed out when the role lacks them. */
export const RunMenuItems = ({ run, gate, onOpen, close }: RunMenuItemsProps) => {
  const locked = gate.mode === 'locked'
  const pick = (d: RunDialog) => () => {
    close()
    onOpen(d)
  }
  return (
    <Menu label="More run actions">
      {run.status !== 'completed' ? (
        <MenuItem icon="stop" disabled={locked} onSelect={pick('cancel')}>
          Cancel run
        </MenuItem>
      ) : null}
      {workflowFile(run.workflow_path) ? (
        <MenuItem icon="workflow" disabled={locked} onSelect={pick('dispatch')}>
          Run workflow
        </MenuItem>
      ) : null}
    </Menu>
  )
}

/** The run page buttons: Rerun with its choices once finished, and a More menu with Cancel run while it runs and Run workflow when the run names its file; hidden when the feature is off, disabled with the reason when the role lacks it. */
export const RunButtons = ({ run, gate, onOpen }: RunButtonsProps) => {
  if (gate.mode === 'hidden') return null
  const running = run.status !== 'completed'
  const locked = gate.mode === 'locked'
  const rerun = locked ? (
    <Button icon="refresh" disabled>
      Rerun
    </Button>
  ) : (
    <Picker
      label="Rerun this run"
      trigger="Rerun"
      caret
      options={isFailedConclusion(run.conclusion) ? RERUN_OPTIONS : RERUN_OPTIONS.slice(0, 1)}
      onSelect={(v) => {
        if (isRunDialog(v)) onOpen(v)
      }}
    />
  )
  const more =
    running || workflowFile(run.workflow_path) ? (
      <Popover
        label="More run actions"
        caret={false}
        placement="end"
        tip="More run actions"
        tipPlacement="below"
        trigger={<Icon name="more" size={16} />}
      >
        {(close) => <RunMenuItems run={run} gate={gate} onOpen={onOpen} close={close} />}
      </Popover>
    ) : null
  const group = (
    <span className="gh-actions" role="group" aria-label="GitHub actions">
      {running ? null : rerun}
      {more}
    </span>
  )
  return locked ? <Tip tip={gate.reason}>{group}</Tip> : group
}

const when = (run: Run): string => `run #${run.id} of ${run.workflow}`

/** Rerun, cancel and dispatch for the run page, each behind a confirmation; the server audits and enforces them. */
export const RunActions = ({ run }: { run: Run }) => {
  const gh = useGitHubActions(run.repo)
  const [open, setOpen] = useState<RunDialog | null>(null)
  const [ref, setRef] = useState(run.branch ?? '')
  const [inputsText, setInputsText] = useState('')
  const parsed = parseInputs(inputsText)
  const file = workflowFile(run.workflow_path)
  const close = (): void => setOpen(null)
  const ask = (d: RunDialog): void => {
    gh.clear()
    setOpen(d)
  }
  const send = async (path: Parameters<typeof gh.run>[0], body: Record<string, unknown>, done: string): Promise<void> => {
    if (await gh.run(path, body, done)) close()
  }
  const base = { repo: run.repo, run_id: run.id }
  const error = gh.status?.kind === 'error' ? gh.status.message : null
  return (
    <>
      <RunButtons run={run} gate={gh.gate} onOpen={ask} />
      <ActionNote status={open ? null : gh.status} onDismiss={gh.clear} />
      <ActionDialog
        open={open === 'rerun'}
        title="Rerun all jobs"
        confirm="Rerun all jobs"
        busy={gh.busy}
        error={error}
        onCancel={close}
        onConfirm={() => void send('github/runs/rerun', base, 'Rerun requested. A new attempt will appear.')}
      >
        <p>
          Start a new attempt of every job of {when(run)}. It uses runner minutes and is recorded in the audit
          log.
        </p>
      </ActionDialog>
      <ActionDialog
        open={open === 'rerun-failed'}
        title="Rerun failed jobs"
        confirm="Rerun failed jobs"
        busy={gh.busy}
        error={error}
        onCancel={close}
        onConfirm={() =>
          void send('github/runs/rerun-failed', base, 'Rerun of the failed jobs requested. A new attempt will appear.')
        }
      >
        <p>
          Start a new attempt of the failed jobs of {when(run)} and the jobs that depend on them. It is recorded
          in the audit log.
        </p>
      </ActionDialog>
      <ActionDialog
        open={open === 'cancel'}
        title="Cancel this run"
        confirm="Cancel run"
        busy={gh.busy}
        error={error}
        onCancel={close}
        onConfirm={() => void send('github/runs/cancel', base, 'Cancellation requested.')}
      >
        <p>Stop {when(run)}. Jobs in progress are interrupted. It is recorded in the audit log.</p>
      </ActionDialog>
      <ActionDialog
        open={open === 'dispatch'}
        title="Run workflow"
        confirm="Run workflow"
        busy={gh.busy}
        error={error}
        disabled={!validRef(ref) || parsed.error !== null}
        onCancel={close}
        onConfirm={() =>
          void send(
            'github/workflows/dispatch',
            { repo: run.repo, workflow: file, ref: ref.trim(), inputs: parsed.inputs },
            'Workflow dispatched. Its run will appear shortly.',
          )
        }
      >
        <p>
          Start <span className="mono">{file}</span> on a branch or tag. GitHub refuses it unless the workflow
          has a <span className="mono">workflow_dispatch</span> trigger.
        </p>
        <TextField label="Branch or tag" value={ref} onChange={setRef} mono />
        <Field label="Inputs" hint="One name=value per line, for the inputs of workflow_dispatch." error={parsed.error ?? undefined}>
          <Textarea mono rows={3} value={inputsText} onChange={(e) => setInputsText(e.target.value)} />
        </Field>
      </ActionDialog>
    </>
  )
}
