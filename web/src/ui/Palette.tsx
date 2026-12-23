import type { KeyboardEvent, ReactNode } from 'react'
import type { Shown } from '../lib/match'
import { lazyOverlay } from './lazy'
import type { IconName } from './Icon'

/** One result of a search: what it is called, the words beside it, what kind of thing it is, and what choosing it does.
 * `to` makes it a link into the app. `onSelect` runs once the search has closed, `work` while it is open: the row then says `done`, or why it failed. */
export type PaletteItem = Shown & {
  id: string
  icon: IconName
  mark?: ReactNode
  group?: string
  to?: string
  onSelect?: () => void
  work?: () => Promise<void> | undefined
  done?: string
  disabled?: boolean
}

export type PalettePlacement = { kind: 'anchored'; to: string; side: 'bottom' | 'right' } | { kind: 'sheet' }

/** `find` gives the results of a text, the best first, and those of an empty one before anything is typed. `typed` is what was typed before the field was there.
 * `onMenu` opens what else can be done with the result that `at` carries, and gives the focus back to `back`. */
export type PaletteProps = {
  open: boolean
  onClose: () => void
  label: string
  placeholder: string
  find: (text: string) => readonly PaletteItem[]
  onGo: (to: string) => void
  emptyText: (text: string) => string
  typed?: () => string
  onMenu?: (at: Element, back: Element) => void
  onItemKey?: (e: KeyboardEvent<HTMLElement>, marked: PaletteItem | undefined) => void
  placement?: PalettePlacement
}

/** A search with its results: a centered dialog or, with a `placement`, a panel hung from the element at `to` or a bottom sheet. */
export const Palette = lazyOverlay<PaletteProps>(() => import('./sdk/Palette').then((m) => m.Palette))
