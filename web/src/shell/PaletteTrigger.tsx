import { useAppDispatch } from '../app/hooks'
import { setPalette } from '../app/uiSlice'
import { Button, Icon, Kbd, Tooltip } from '../ui'
import { paletteHint } from './shortcuts'

const LABEL = 'Search or jump to'
const KEYS = { 'aria-haspopup': 'dialog', 'aria-keyshortcuts': 'Control+K Meta+K' } as const

/** The field at the head of the menu: it opens the search over every page, repository, run and action. */
export const PaletteRow = ({ expanded, onOpen }: { expanded: boolean; onOpen: () => void }) => {
  const dispatch = useAppDispatch()
  return (
    <Tooltip title={`${LABEL} · ${paletteHint}`} placement="right" disabled={expanded}>
      {(bind) => (
        <button
          {...bind}
          type="button"
          className="nav-search"
          aria-label={LABEL}
          {...KEYS}
          onClick={() => {
            onOpen()
            dispatch(setPalette(true))
          }}
        >
          <Icon name="search" />
          <span className="nav-label">Search</span>
          <span className="nav-key" aria-hidden>
            <Kbd>{paletteHint}</Kbd>
          </span>
        </button>
      )}
    </Tooltip>
  )
}

/** The same search from the top bar, where the menu is a drawer. */
export const PaletteTrigger = () => {
  const dispatch = useAppDispatch()
  return (
    <Button
      variant="ghost"
      icon="search"
      aria-label={LABEL}
      {...KEYS}
      onClick={() => dispatch(setPalette(true))}
    />
  )
}
