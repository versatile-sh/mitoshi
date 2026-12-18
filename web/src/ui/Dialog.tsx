import type { ReactNode } from 'react'
import { lazyOverlay } from './lazy'

export type DialogProps = {
  open: boolean
  onClose: () => void
  title: string
  size?: 'md' | 'lg'
  children: ReactNode
}

/** A modal sheet with a title and a close button; its chunk loads on first open. */
export const Dialog = lazyOverlay<DialogProps>(() => import('./sdk/Dialog').then((m) => m.Dialog))
