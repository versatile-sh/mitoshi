import type { ReactNode } from 'react'
import { lazyOverlay } from './lazy'

export type PopoverAtProps = {
  open: boolean
  at: string
  label: string
  onClose: () => void
  children: (close: () => void) => ReactNode
}

/** A popover without a trigger of its own, below the element with the id `at`, which gets the focus back; its owner says when it opens. */
export const PopoverAt = lazyOverlay<PopoverAtProps>(() => import('./sdk/PopoverAt').then((m) => m.PopoverAt))
