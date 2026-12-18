import { type ReactNode } from 'react'
import { MOTION } from '../lib/motion'
import { useLinger } from './useLinger'
import { useModal } from './useModal'

export type DrawerProps = {
  open: boolean
  onClose: () => void
  label: string
  side?: 'start' | 'end'
  className?: string
  children: ReactNode
}

export const Drawer = ({ open, onClose, label, side = 'start', className, children }: DrawerProps) => {
  const ref = useModal(open)
  const shown = useLinger(open, MOTION.out)
  return (
    <dialog
      ref={ref}
      className={['drawer', className ?? ''].filter(Boolean).join(' ')}
      data-side={side}
      aria-label={label}
      onClose={onClose}
      onClick={(e) => {
        if (e.target === e.currentTarget) onClose()
      }}
    >
      {shown ? children : null}
    </dialog>
  )
}
