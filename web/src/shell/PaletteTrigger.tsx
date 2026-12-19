import { useAppDispatch } from '../app/hooks'
import { setPalette } from '../app/uiSlice'
import { Kbd, SearchTrigger } from '../ui'
import { paletteHint } from './shortcuts'

const LABEL = 'Search or jump to'

/** The one trigger of the command palette, shown in the top bar and at the head of the sidebar; `onNavigate` runs first so a drawer closes. */
export const PaletteTrigger = ({ onNavigate }: { onNavigate?: () => void }) => {
  const dispatch = useAppDispatch()
  return (
    <SearchTrigger
      label={LABEL}
      placeholder={`${LABEL}…`}
      trailing={<Kbd>{paletteHint}</Kbd>}
      aria-haspopup="dialog"
      aria-keyshortcuts="Control+K Meta+K"
      onClick={() => {
        onNavigate?.()
        dispatch(setPalette(true))
      }}
    />
  )
}
