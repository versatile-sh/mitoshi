import type { ReactNode } from 'react'
import { Banner, Button, Dialog, DialogActions } from '../../ui'
import type { ActionStatus } from './types'
import './actions.css'

export type ConfirmViewProps = {
  confirm: string
  keep?: string
  busy: boolean
  error: string | null
  disabled?: boolean
  onConfirm: () => void
  onCancel: () => void
  children: ReactNode
}

/** The body of every action dialog: what will happen, an inline error to retry from, the way out (`keep` names it) and the confirm button. */
export const ConfirmView = ({
  confirm,
  keep = 'Cancel',
  busy,
  error,
  disabled = false,
  onConfirm,
  onCancel,
  children,
}: ConfirmViewProps) => (
  <form
    className="gh-confirm"
    onSubmit={(e) => {
      e.preventDefault()
      if (!busy && !disabled) onConfirm()
    }}
  >
    {children}
    {error ? (
      <p className="field-error" role="alert">
        {error}
      </p>
    ) : null}
    <DialogActions>
      <Button variant="ghost" onClick={onCancel}>
        {keep}
      </Button>
      <Button variant="primary" type="submit" disabled={busy || disabled}>
        {busy ? 'Sending' : confirm}
      </Button>
    </DialogActions>
  </form>
)

export type ActionDialogProps = ConfirmViewProps & { open: boolean; title: string }

/** A confirmation dialog around `ConfirmView`. */
export const ActionDialog = ({ open, title, onCancel, ...view }: ActionDialogProps) => (
  <Dialog open={open} onClose={onCancel} title={title}>
    <ConfirmView {...view} onCancel={onCancel} />
  </Dialog>
)

export type ActionNoteProps = { status: ActionStatus | null; onDismiss: () => void }

/** The inline result of the last action: done and demo as information, an error as a danger banner. */
export const ActionNote = ({ status, onDismiss }: ActionNoteProps) =>
  status ? (
    <Banner
      tone={status.kind === 'error' ? 'danger' : 'info'}
      icon={status.kind === 'done' ? 'check' : status.kind === 'demo' ? 'info' : 'alert'}
      onDismiss={onDismiss}
    >
      {status.message}
    </Banner>
  ) : null
