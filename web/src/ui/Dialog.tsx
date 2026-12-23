import type { ReactNode } from 'react'
import { lazyOverlay } from './lazy'

export type DialogProps = {
  open: boolean
  onClose: () => void
  title: string
  size?: 'md' | 'wide' | 'lg' | 'full'
  children: ReactNode
}

type DialogActionsProps = { children: ReactNode; aside?: ReactNode }

/** The end of a dialog: what leaves it, then what does the thing, always in view at the bottom right; `aside` holds what undoes or removes, apart at the left. */
export const DialogActions = ({ children, aside }: DialogActionsProps) => (
  <div className="dialog-actions">
    {aside ? <div className="dialog-aside">{aside}</div> : null}
    {children}
  </div>
)

/** A modal sheet with a title and a close button, a bottom sheet on a phone; `full` is as wide as the window, for a picture. Its chunk loads on first open. */
export const Dialog = lazyOverlay<DialogProps>(() => import('./sdk/Dialog').then((m) => m.Dialog))
