import { useAppDispatch, useAppSelector } from '../app/hooks'
import { repoOf, useRoute } from '../app/route'
import { openRepoPalette, setPalette } from '../app/uiSlice'
import { RepoMark } from '../features/fleet/RepoMark'
import { Icon, Kbd, RepoName } from '../ui'
import { paletteHint } from './shortcuts'

const SEARCH = 'Search or jump to'

type Props = { expanded: boolean; onNavigate?: () => void }

/** The open repository; a click opens the command palette on the repositories. Nothing renders without an open repository. */
export const RepoSwitcher = ({ expanded, onNavigate }: Props) => {
  const dispatch = useAppDispatch()
  const remembered = useAppSelector((s) => s.ui.repo)
  const route = useRoute(remembered)
  const current = repoOf(route) ?? ''
  if (!current) return null
  return (
    <button
      type="button"
      className="popover-trigger switcher-btn"
      aria-label={`Switch repository, open: ${current}`}
      aria-haspopup="dialog"
      onClick={() => {
        onNavigate?.()
        dispatch(openRepoPalette())
      }}
    >
      <RepoMark repo={current} />
      <span className="switcher-name" aria-hidden={!expanded}>
        <RepoName repo={current} />
      </span>
    </button>
  )
}

/** A search field look-alike that opens the command palette. */
export const SearchRow = ({ expanded, onNavigate }: Props) => {
  const dispatch = useAppDispatch()
  return (
    <button
      type="button"
      className="popover-trigger switcher-btn search-row"
      aria-label={SEARCH}
      aria-haspopup="dialog"
      aria-keyshortcuts="Control+K Meta+K"
      onClick={() => {
        onNavigate?.()
        dispatch(setPalette(true))
      }}
    >
      <span className="avatar avatar-md" aria-hidden>
        <Icon name="search" size={14} />
      </span>
      <span className="switcher-name" aria-hidden={!expanded}>
        {SEARCH}…
      </span>
      <span className="switcher-key" aria-hidden>
        <Kbd>{paletteHint}</Kbd>
      </span>
    </button>
  )
}
