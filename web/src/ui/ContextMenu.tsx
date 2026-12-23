import type { IconName } from './Icon'
import { lazyOverlay } from './lazy'
import type { PressPoint } from './pressPoint'

/** Where the menu opens: at the point of a press, or below the element `from`, which gets the focus back unless `back` is named. */
export type ContextMenuPlace = {
  at: PressPoint | null
  from: Element
  back?: Element
}

/** `to` makes it a link that opens in a new tab; `done` is what an item says once its promise is kept, before the menu closes. */
export type ContextMenuItem = {
  id: string
  label: string
  icon: IconName
  to?: string
  done?: string
  disabled?: boolean
}

export type ContextMenuGroup = { items: ContextMenuItem[]; note?: string }

export type ContextMenuProps = {
  open: boolean
  place: ContextMenuPlace | null
  label: string
  groups: ContextMenuGroup[]
  onAct: (id: string) => void | Promise<void>
  onClose: () => void
}

/** The menu of the right button, with no trigger of its own: its owner says when and where. An action that fails says why in its item. */
export const ContextMenu = lazyOverlay<ContextMenuProps>(() =>
  import('./sdk/ContextMenu').then((m) => m.ContextMenu),
)
