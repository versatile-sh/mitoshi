import { useAppSelector } from '../app/hooks'
import { repoOf, useRoute } from '../app/route'
import { RepoMark } from '../features/fleet/RepoMark'
import { Icon, Kbd, RepoName } from '../ui'
import { useBrowserTrigger } from './browserOpener'

const LABEL = 'Browse repositories'

/** The sidebar button that opens the repository browser from itself; it shows the open repository and the shortcut. */
export const RepoSwitcher = ({ expanded, onNavigate }: { expanded: boolean; onNavigate?: () => void }) => {
  const remembered = useAppSelector((s) => s.ui.repo)
  const route = useRoute(remembered)
  const current = repoOf(route) ?? ''
  const trigger = useBrowserTrigger('switcher', onNavigate)
  return (
    <button
      type="button"
      className="popover-trigger switcher-btn"
      aria-label={current ? `${LABEL}, open: ${current}` : LABEL}
      {...trigger}
    >
      {current ? (
        <RepoMark repo={current} />
      ) : (
        <span className="avatar avatar-md" aria-hidden>
          <Icon name="search" size={14} />
        </span>
      )}
      <span className="switcher-name" aria-hidden={!expanded}>
        {current ? <RepoName repo={current} /> : LABEL}
      </span>
      <span className="switcher-key" aria-hidden>
        <Kbd>b</Kbd>
      </span>
    </button>
  )
}
