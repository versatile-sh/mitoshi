import type { ReactNode } from 'react'
import { Button } from './Button'
import { lazyOverlay } from './lazy'

export type DrawerProps = {
  open: boolean
  onClose: () => void
  label: string
  side?: 'start' | 'end'
  className?: string
  /** What takes the focus when it opens, instead of its first button. */
  initialFocus?: () => HTMLElement | null
  children: ReactNode
}

/** A sheet that slides in from an edge; its chunk loads on first open. */
export const Drawer = lazyOverlay<DrawerProps>(() => import('./sdk/Drawer').then((m) => m.Drawer))

export type DrawerHeadProps = {
  title: string
  sub?: ReactNode
  actions?: ReactNode
  closeLabel?: string
  onClose: () => void
}

/** The top of a sheet: what it shows, where that belongs, what can be done with it and the button that closes it. */
export const DrawerHead = ({ title, sub, actions, closeLabel = 'Close', onClose }: DrawerHeadProps) => (
  <header className="drawer-head">
    <div className="drawer-titles">
      <h2 className="drawer-title">{title}</h2>
      {sub ? <div className="drawer-sub">{sub}</div> : null}
    </div>
    {actions ? <div className="drawer-tools">{actions}</div> : null}
    <Button variant="ghost" icon="x" className="drawer-close" aria-label={closeLabel} onClick={onClose} />
  </header>
)
