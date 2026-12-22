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

const AGAIN = [
  { value: 'rerun', text: 'All jobs' },
  { value: 'rerun-failed', text: 'Only the failed jobs' },
]

const isRunDialog = (v: string): v is RunDialog => v === 'rerun' || v === 'rerun-failed'

export type RunMenuItemsProps = RunButtonsProps & { close: () => void }

const hasMore = (run: Run): boolean => workflowFile(run.workflow_path) !== null || Boolean(run.url)

/** What else can be done with a run: start its workflow on another branch when the run names its file, and open it on GitHub. */
export const RunMenuItems = ({ run, gate, onOpen, close }: RunMenuItemsProps) => (
  <Menu label="More run actions">
    {workflowFile(run.workflow_path) ? (
      <MenuItem
        icon="workflow"
        disabled={gate.mode !== 'open'}
        onSelect={() => {
          close()
          onOpen('dispatch')
        }}
      >
        Run workflow
      </MenuItem>
    ) : null}
    {run.url ? (
      <MenuItem icon="external" href={run.url} onSelect={close}>
        Open on GitHub
      </MenuItem>
    ) : null}
  </Menu>
)

/** The one button that acts on a run as it is: Cancel run while it runs, Run again with its choices once it ended. */
const MainButton = ({ run, gate, onOpen }: RunButtonsProps) => {
  if (gate.mode === 'hidden') return null
  const running = run.status !== 'completed'
  if (gate.mode === 'locked')
    return (
      <Tip tip={gate.reason} placement="below" align="end">
        <Button variant="ghost" icon={running ? 'stop' : 'refresh'} disabled>
          {running ? 'Cancel run' : 'Run again'}
        </Button>
      </Tip>
    )
  if (running)
    return (
      <Button variant="ghost" icon="stop" aria-haspopup="dialog" onClick={() => onOpen('cancel')}>
        Cancel run
      </Button>
    )
  if (!isFailedConclusion(run.conclusion))
    return (
      <Button variant="ghost" icon="refresh" aria-haspopup="dialog" onClick={() => onOpen('rerun')}>
        Run again
      </Button>
    )
  return (
    <Picker
      label="Run again"
      triggerClassName="is-quiet"
      trigger={
        <>
          <Icon name="refresh" />
          Run again
        </>
      }
      placement="end"
      options={AGAIN}
      onSelect={(v) => {
        if (isRunDialog(v)) onOpen(v)
      }}
    />
  )
}

/** The buttons of a run, always in sight: the one that acts on it and a menu with the rest. When the server or the role does not allow them they are greyed out and say why. */
export const RunButtons = ({ run, gate, onOpen }: RunButtonsProps) => (
  <span className="gh-actions" role="group" aria-label="GitHub actions">
    <MainButton run={run} gate={gate} onOpen={onOpen} />
    {hasMore(run) ? (
      <Popover
        label="More run actions"
        caret={false}
        placement="end"
        tip="More run actions"
        tipPlacement="below"
        triggerClassName="is-quiet"
        trigger={<Icon name="more" size={16} />}
      >
        {(close) => <RunMenuItems run={run} gate={gate} onOpen={onOpen} close={close} />}
      </Popover>
    ) : null}
  </span>
)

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
  const send = async (
    path: Parameters<typeof gh.run>[0],
    body: Record<string, unknown>,
    done: string,
  ): Promise<void> => {
    if (await gh.run(path, body, done)) close()
  }
  const base = { repo: run.repo, run_id: run.id }
  const error = gh.status?.kind === 'error' ? gh.status.message : null
  return (
    <>
      <RunButtons run={run} gate={gh.runGate} onOpen={ask} />
      <ActionNote status={open ? null : gh.status} onDismiss={gh.clear} />
      <ActionDialog
        open={open === 'rerun'}
        title="Run all jobs again?"
        confirm="Run again"
        busy={gh.busy}
        error={error}
        onCancel={close}
        onConfirm={() =>
          void send(
            'github/runs/rerun',
            base,
            'Asked GitHub to run it again. The new attempt will appear here.',
          )
        }
      >
        <p>
          Start a new attempt of every job of {when(run)}. It uses runner minutes and is recorded in the audit
          log.
        </p>
      </ActionDialog>
      <ActionDialog
        open={open === 'rerun-failed'}
        title="Run the failed jobs again?"
        confirm="Run again"
        busy={gh.busy}
        error={error}
        onCancel={close}
        onConfirm={() =>
          void send(
            'github/runs/rerun-failed',
            base,
            'Asked GitHub to run the failed jobs again. The new attempt will appear here.',
          )
        }
      >
        <p>
          Start a new attempt of the failed jobs of {when(run)} and the jobs that depend on them. It is
          recorded in the audit log.
        </p>
      </ActionDialog>
      <ActionDialog
        open={open === 'cancel'}
        title="Cancel this run?"
        confirm="Cancel run"
        keep="Keep it running"
        busy={gh.busy}
        error={error}
        onCancel={close}
        onConfirm={() => void send('github/runs/cancel', base, 'Asked GitHub to cancel the run.')}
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
        <Field
          label="Inputs"
          hint="One name=value per line, for the inputs of workflow_dispatch."
          error={parsed.error ?? undefined}
        >
          <Textarea mono rows={3} value={inputsText} onChange={(e) => setInputsText(e.target.value)} />
        </Field>
      </ActionDialog>
    </>
  )
}
