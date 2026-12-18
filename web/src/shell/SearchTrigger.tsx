import { useAppDispatch } from '../app/hooks'
import { setPalette } from '../app/uiSlice'
import { Icon, Kbd } from '../ui'

const mac = typeof navigator !== 'undefined' && /Mac|iPhone|iPad/.test(navigator.userAgent)

export const SearchTrigger = () => {
  const dispatch = useAppDispatch()
  return (
    <button
      type="button"
      className="search-trigger"
      aria-label="Search or jump to"
      aria-keyshortcuts="Control+K Meta+K"
      onClick={() => dispatch(setPalette(true))}
    >
      <Icon name="search" />
      <span className="search-trigger-text">Search or jump to</span>
      <Kbd>{mac ? '⌘K' : 'Ctrl K'}</Kbd>
    </button>
  )
}
