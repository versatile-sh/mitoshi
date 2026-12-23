import type { RefObject } from 'react'
import { MenuItem } from '@ui-sdk/react/menu'
import { closeLarge, openLarge, useLarge } from '../../lib/panelLink'
import { Icon } from '../Icon'

const SIZE = 'size'
const WORTH_IT = 0.8

const canGrow = (panel: HTMLElement | null): boolean => {
  const room = panel?.closest('.page')?.parentElement
  if (!panel || !room || !panel.classList.contains('cell')) return false
  const { width, height } = panel.getBoundingClientRect()
  return width * height < room.clientWidth * room.clientHeight * WORTH_IT
}

/** Gives a panel the whole page, or puts it back; it is left out where the panel would hardly grow. */
export const SizeItem = ({ id, panel }: { id: string; panel: RefObject<HTMLElement | null> }) => {
  const large = useLarge(id)
  if (!large && !canGrow(panel.current)) return null
  return (
    <MenuItem value={SIZE}>
      <Icon name={large ? 'fit' : 'expand'} />
      <span>{large ? 'Restore' : 'Maximise'}</span>
    </MenuItem>
  )
}

/** Does what `SizeItem` says; false when the value is another item. */
export const actOnSize = (id: string, large: boolean, value: string): boolean => {
  if (value !== SIZE) return false
  if (large) closeLarge()
  else openLarge(id)
  return true
}
