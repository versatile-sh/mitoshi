import { useRef } from 'react'
import { Dialog as Root, DialogBackdrop, DialogClose, DialogContent, DialogTitle } from '@ui-sdk/react/dialog'
import { AutoHeight } from '../AutoHeight'
import type { DialogProps } from '../Dialog'
import { firstField, usesFinger } from '../firstField'
import { Icon } from '../Icon'
import { useKept } from '../useKept'
import './sdk.css'

const firstFocus = (body: HTMLElement | null): HTMLElement | null =>
  usesFinger()
    ? null
    : (firstField(body) ??
      body?.closest('.dialog')?.querySelector<HTMLElement>('.dialog-head button') ??
      null)

export const Dialog = ({ open, onClose, title, size = 'md', children }: DialogProps) => {
  const shown = useKept(open, { title, children })
  const body = useRef<HTMLDivElement>(null)
  return (
    <Root
      open={open}
      onOpenChange={(next) => {
        if (!next) onClose()
      }}
    >
      <DialogBackdrop />
      <DialogContent
        className={`dialog dialog-${size}`}
        data-size={size}
        initialFocus={() => firstFocus(body.current)}
      >
        <header data-slot="sheet-head" className="dialog-head">
          <DialogTitle className="dialog-title">{shown.title}</DialogTitle>
          <DialogClose aria-label="Close" className="btn btn-ghost btn-icon">
            <Icon name="x" />
          </DialogClose>
        </header>
        <AutoHeight>
          <div ref={body} data-slot="sheet-body" className="dialog-body">
            {shown.children}
          </div>
        </AutoHeight>
      </DialogContent>
    </Root>
  )
}
