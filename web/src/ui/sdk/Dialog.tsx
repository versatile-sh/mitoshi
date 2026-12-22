import { Dialog as Root, DialogBackdrop, DialogClose, DialogContent, DialogTitle } from '@ui-sdk/react/dialog'
import { AutoHeight } from '../AutoHeight'
import type { DialogProps } from '../Dialog'
import { Icon } from '../Icon'
import { useKept } from '../useKept'
import './sdk.css'

export const Dialog = ({ open, onClose, title, size = 'md', children }: DialogProps) => {
  const shown = useKept(open, { title, children })
  return (
    <Root
      open={open}
      onOpenChange={(next) => {
        if (!next) onClose()
      }}
    >
      <DialogBackdrop />
      <DialogContent className={`dialog dialog-${size}`} data-size={size}>
        <header data-slot="sheet-head" className="dialog-head">
          <DialogTitle className="dialog-title">{shown.title}</DialogTitle>
          <DialogClose aria-label="Close" className="btn btn-ghost btn-icon">
            <Icon name="x" />
          </DialogClose>
        </header>
        <AutoHeight>
          <div data-slot="sheet-body" className="dialog-body">
            {shown.children}
          </div>
        </AutoHeight>
      </DialogContent>
    </Root>
  )
}
