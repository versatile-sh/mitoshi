import { useEffect, useRef, type ReactNode } from 'react'

export type DrawerProps = { open: boolean; onClose: () => void; label: string; children: ReactNode }

export const Drawer = ({ open, onClose, label, children }: DrawerProps) => {
  const ref = useRef<HTMLDialogElement>(null)
  useEffect(() => {
    const d = ref.current
    if (!d) return
    if (open && !d.open) d.showModal()
    if (!open && d.open) d.close()
  }, [open])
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
