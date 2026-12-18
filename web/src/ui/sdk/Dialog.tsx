import { Dialog as Root, DialogBackdrop, DialogClose, DialogContent, DialogTitle } from '@ui-sdk/react/dialog'
import type { DialogProps } from '../Dialog'
import { Icon } from '../Icon'

export type { DialogProps }

export const Dialog = ({ open, onClose, title, size = 'md', children }: DialogProps) => (
  <Root
    open={open}
    onOpenChange={(next) => {
      if (!next) onClose()
    }}
  >
    <DialogBackdrop />
    <DialogContent data-size={size}>
      <header data-slot="sheet-head">
        <DialogTitle>{title}</DialogTitle>
        <DialogClose aria-label="Close" className="btn btn-ghost btn-icon">
          <Icon name="x" />
        </DialogClose>
      </header>
      <div data-slot="sheet-body">{children}</div>
    </DialogContent>
  </Root>
)
