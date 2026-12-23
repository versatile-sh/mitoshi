import { useState, type ReactNode } from 'react'
import { isFailedConclusion } from '../../model/conclusion'
import type { Run, RunView } from '../../model/types'
import { Button, Field, Icon, Menu, MenuItem, Picker, Popover, Textarea, TextField, Tip } from '../../ui'
import { ActionDialog } from './ActionDialog'
import { parseInputs, validRef, workflowFile, type Gate } from './derive'
import { RunConfirm } from './RunConfirm'
import type { RunAsk } from './runQuestion'
import { useGitHubActions } from './useGitHubActions'
import './actions.css'

export type RunDialog = RunAsk | 'dispatch'

export type RunButtonsProps = {
  run: Run
  gate: Gate
  onOpen: (d: RunDialog) => void
  more?: ((close: () => void) => ReactNode) | undefined
}

const AGAIN = [
  { value: 'rerun', text: 'All jobs' },
  { value: 'rerun-failed', text: 'Only the failed jobs' },
]

const isRunDialog = (v: string): v is RunDialog => v === 'rerun' || v === 'rerun-failed'

export type RunMenuItemsProps = RunButtonsProps & { close: () => void }

const hasMore = (run: Run): boolean => workflowFile(run.workflow_path) !== null || Boolean(run.url)

/** What else can be done with a run: start its workflow on another branch when the run names its file, open it on GitHub, and `more` that the page adds. */
export const RunMenuItems = ({ run, gate, onOpen, close, more }: RunMenuItemsProps) => (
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
    {more?.(close)}
  </Menu>
)

/** The one button that acts on a run as it is: Cancel run while it runs, Run again with its choices once it ended. */
const MainButton = ({ run, gate, onOpen }: Omit<RunButtonsProps, 'more'>) => {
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
export const RunButtons = ({ run, gate, onOpen, more }: RunButtonsProps) => (
  <span className="gh-actions" role="group" aria-label="GitHub actions">
    <MainButton run={run} gate={gate} onOpen={onOpen} />
    {hasMore(run) || more ? (
      <Popover
        label="More run actions"
        caret={false}
        placement="end"
        tip="More run actions"
        tipPlacement="below"
        triggerClassName="is-quiet"
        trigger={<Icon name="more" size={16} />}
      >
        {(close) => <RunMenuItems run={run} gate={gate} onOpen={onOpen} close={close} more={more} />}
      </Popover>
    ) : null}
  </span>
)

export type RunActionsProps = { run: Run; view?: RunView | undefined; more?: RunButtonsProps['more'] }

/** Rerun, cancel and dispatch for the run page, each behind a question that is answered in place; `view` is absent when the attempt on screen is not the newest. */
export const RunActions = ({ run, view, more }: RunActionsProps) => {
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
  const dispatch = (): void => {
    const body = { repo: run.repo, workflow: file, ref: ref.trim(), inputs: parsed.inputs }
    const done = `GitHub starts ${file} on ${ref.trim()}. Its run appears under Runs in a moment.`
    void gh.run('github/workflows/dispatch', body, done)
  }
  return (
    <>
      <RunButtons run={run} gate={gh.runGate} onOpen={ask} more={more} />
      <RunConfirm ask={open === 'dispatch' ? null : open} run={run} view={view} gh={gh} onClose={close} />
      <ActionDialog
        open={open === 'dispatch'}
        title="Run workflow"
        confirm="Run workflow"
        busy={gh.busy}
        status={gh.status}
        disabled={!validRef(ref) || parsed.error !== null}
        onCancel={close}
        onConfirm={dispatch}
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
