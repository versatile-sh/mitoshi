import type { ReactNode } from 'react'
import { lazyOverlay } from './lazy'

export type DrawerProps = {
  open: boolean
  onClose: () => void
  label: string
  side?: 'start' | 'end'
  className?: string
  children: ReactNode
}

/** A sheet that slides in from an edge; its chunk loads on first open. */
export const Drawer = lazyOverlay<DrawerProps>(() => import('./sdk/Drawer').then((m) => m.Drawer))
