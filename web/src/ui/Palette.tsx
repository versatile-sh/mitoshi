import type { KeyboardEvent, ReactNode } from 'react'
import { lazyOverlay } from './lazy'
import type { IconName } from './Icon'

export type PaletteItem = {
  id: string
  group: string
  label: string
  detail?: string
  icon: IconName
  mark?: ReactNode
  trailing?: ReactNode
  onSelect: () => void
}

export type PaletteProps = {
  open: boolean
  onClose: () => void
  label: string
  placeholder: string
  query: string
  onQuery: (q: string) => void
  items: PaletteItem[]
  emptyText: string
  header?: ReactNode
  foot?: (highlighted: string | null) => ReactNode
  onItemKey?: (e: KeyboardEvent<HTMLElement>, highlighted: string | null) => void
}

/** The command palette: a dialog with a search field and grouped actions; its chunk loads on first open. */
export const Palette = lazyOverlay<PaletteProps>(() => import('./sdk/Palette').then((m) => m.Palette))
