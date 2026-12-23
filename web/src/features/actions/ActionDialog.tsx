import type { ReactNode } from 'react'
import { Button, Dialog, DialogActions } from '../../ui'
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

const Answer = ({ children, onClose }: { children: ReactNode; onClose: () => void }) => (
  <div className="gh-confirm">
    <p role="status">{children}</p>
    <DialogActions>
      <Button variant="primary" autoFocus onClick={onClose}>
        Close
      </Button>
    </DialogActions>
  </div>
)

export type ActionDialogProps = Omit<ConfirmViewProps, 'error'> & {
  open: boolean
  title: string
  status: ActionStatus | null
}

/** A question before something is changed on GitHub. What GitHub said then stands in the same place: an error under the question, to send it again, and anything else instead of it. */
export const ActionDialog = ({ open, title, status, onCancel, ...view }: ActionDialogProps) =>
  status && status.kind !== 'error' ? (
    <Dialog open={open} onClose={onCancel} title={status.kind === 'demo' ? 'Not sent' : 'Sent to GitHub'}>
      <Answer onClose={onCancel}>{status.message}</Answer>
    </Dialog>
  ) : (
    <Dialog open={open} onClose={onCancel} title={title}>
      <ConfirmView {...view} error={status?.message ?? null} onCancel={onCancel} />
    </Dialog>
  )
