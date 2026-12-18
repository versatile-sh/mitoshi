import { type ReactNode } from 'react'
import { useModal } from './useModal'

export type DrawerProps = { open: boolean; onClose: () => void; label: string; children: ReactNode }

export const Drawer = ({ open, onClose, label, children }: DrawerProps) => {
  const ref = useModal(open)
  return (
    <dialog
      ref={ref}
      className="drawer"
      aria-label={label}
      onClose={onClose}
      onClick={(e) => {
        if (e.target === e.currentTarget) onClose()
      }}
    >
      {open ? children : null}
    </dialog>
  )
}
