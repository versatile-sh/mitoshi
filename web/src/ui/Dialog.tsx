import { useId, type ReactNode } from 'react'
import { MOTION } from '../lib/motion'
import { AutoHeight } from './AutoHeight'
import { Button } from './Button'
import { useLinger } from './useLinger'
import { useModal } from './useModal'

export type DialogProps = {
  open: boolean
  onClose: () => void
  title: string
  size?: 'md' | 'lg'
  children: ReactNode
}

export const Dialog = ({ open, onClose, title, size = 'md', children }: DialogProps) => {
  const ref = useModal(open)
  const shown = useLinger(open, MOTION.out)
  const id = useId()
  return (
    <dialog
      ref={ref}
      className={size === 'lg' ? 'dialog dialog-lg' : 'dialog'}
      aria-labelledby={id}
      onClose={onClose}
      onClick={(e) => {
        if (e.target === e.currentTarget) onClose()
      }}
    >
      <div className="dialog-box">
        <header className="dialog-head">
          <h2 id={id} className="dialog-title">
            {title}
          </h2>
          <Button variant="ghost" icon="x" aria-label="Close" onClick={onClose} />
        </header>
        <AutoHeight>
          <div className="dialog-body">{shown ? children : null}</div>
        </AutoHeight>
      </div>
    </dialog>
  )
}
