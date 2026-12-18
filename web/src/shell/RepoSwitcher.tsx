import { useAppDispatch, useAppSelector } from '../app/hooks'
import { repoOf, useRoute } from '../app/route'
import { openBrowser } from '../app/workspaceSlice'
import { RepoMark } from '../features/fleet/RepoMark'
import { Icon, Kbd, RepoName, SideTip } from '../ui'

const LABEL = 'Browse repositories'

/** The sidebar's way into the repository browser; it shows the open repository and the shortcut. */
export const RepoSwitcher = ({ expanded, onNavigate }: { expanded: boolean; onNavigate?: () => void }) => {
  const dispatch = useAppDispatch()
  const remembered = useAppSelector((s) => s.ui.repo)
  const route = useRoute(remembered)
  const current = repoOf(route) ?? ''
  return (
    <SideTip title={current || LABEL} {...(current ? { description: LABEL } : {})} disabled={expanded}>
      {(bind) => (
        <button
          {...bind}
          type="button"
          className="popover-trigger switcher-btn"
          aria-label={current ? `${LABEL}, open: ${current}` : LABEL}
          aria-haspopup="dialog"
          onClick={() => {
            onNavigate?.()
            dispatch(openBrowser())
          }}
        >
          {current ? (
            <RepoMark repo={current} />
          ) : (
            <span className="avatar avatar-md" aria-hidden>
              <Icon name="search" size={14} />
            </span>
          )}
          {expanded ? (
            <>
              <span className="switcher-name">{current ? <RepoName repo={current} /> : LABEL}</span>
              <Kbd>b</Kbd>
            </>
          ) : null}
        </button>
      )}
    </SideTip>
  )
}
