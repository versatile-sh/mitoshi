import type { ReactNode } from 'react'
import { lazyOverlay } from './lazy'

export type DialogProps = {
  open: boolean
  onClose: () => void
  title: string
  size?: 'md' | 'wide' | 'lg' | 'full'
  children: ReactNode
}

/** A modal sheet with a title and a close button, a bottom sheet on a phone; `full` is as wide as the window, for a picture. Its chunk loads on first open. */
export const Dialog = lazyOverlay<DialogProps>(() => import('./sdk/Dialog').then((m) => m.Dialog))
