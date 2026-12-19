import { useAppDispatch } from '../app/hooks'
import { setPalette } from '../app/uiSlice'
import { Kbd, SearchTrigger } from '../ui'
import { paletteHint } from './shortcuts'

const LABEL = 'Search or jump to'

/** The one trigger of the command palette, in the top bar. */
export const PaletteTrigger = () => {
  const dispatch = useAppDispatch()
  return (
    <SearchTrigger
      label={LABEL}
      placeholder={`${LABEL}…`}
      trailing={<Kbd>{paletteHint}</Kbd>}
      aria-haspopup="dialog"
      aria-keyshortcuts="Control+K Meta+K"
      onClick={() => dispatch(setPalette(true))}
    />
  )
}
