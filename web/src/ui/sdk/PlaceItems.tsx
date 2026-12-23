import { MenuItem, MenuSeparator } from '@ui-sdk/react/menu'
import { Icon } from '../Icon'
import type { PanelPlace } from '../PanelPlace'

const PREFIX = 'place:'

/** What a board does with a panel, at the top of the menu of that panel. */
export const PlaceItems = ({ place }: { place: PanelPlace | null }) =>
  place && place.actions.length > 0 ? (
    <>
      {place.actions.map((a) => (
        <MenuItem key={a.label} value={`${PREFIX}${a.label}`} disabled={a.disabled ?? false}>
          <Icon name={a.icon} />
          <span>{a.label}</span>
        </MenuItem>
      ))}
      <MenuSeparator />
    </>
  ) : null

/** Does what an item of the board stands for; false when the value is not one of them. */
export const actOnPlace = (place: PanelPlace | null, value: string): boolean => {
  const action = place?.actions.find((a) => `${PREFIX}${a.label}` === value)
  action?.run?.()
  return action !== undefined
}
