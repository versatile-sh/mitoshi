import { useAppDispatch, useAppSelector } from '../app/hooks'
import { repoOf, useRoute } from '../app/route'
import { openRepoPalette, setPalette } from '../app/uiSlice'
import { RepoMark } from '../features/fleet/RepoMark'
import { Icon, Kbd, RepoName } from '../ui'
import { paletteHint } from './shortcuts'

const SEARCH = 'Search or jump to'

type Props = { expanded: boolean; onNavigate?: () => void }

/** The repository in work, always shown: the one in the address, else the last one used, else a prompt to pick; a click opens the command palette on the repositories. */
export const RepoSwitcher = ({ expanded, onNavigate }: Props) => {
  const dispatch = useAppDispatch()
  const remembered = useAppSelector((s) => s.ui.repo)
  const route = useRoute(remembered)
  const current = repoOf(route) || remembered
  return (
    <div className="repo-pin-box" role="group" aria-label="Repository in work">
      <span className="repo-pin-label" aria-hidden={!expanded}>
        Repository
      </span>
      <button
        type="button"
        className="popover-trigger switcher-btn repo-pin"
        aria-label={current ? `Switch repository, open: ${current}` : 'Pick a repository'}
        aria-haspopup="dialog"
        title={current || undefined}
        onClick={() => {
          onNavigate?.()
          dispatch(openRepoPalette())
        }}
      >
        {current ? (
          <RepoMark repo={current} />
        ) : (
          <span className="avatar avatar-md" aria-hidden>
            <Icon name="repo" size={14} />
          </span>
        )}
        <span className="switcher-name" aria-hidden={!expanded}>
          {current ? <RepoName repo={current} /> : <span className="muted">Pick a repository</span>}
        </span>
        <Icon name="selector" size={12} />
      </button>
    </div>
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
