import { useConfig } from '../app/config'
import { useAppDispatch } from '../app/hooks'
import { toggleSidebar } from '../app/uiSlice'
import { useOverview } from '../features/overview/api'
import { Button, RouteLink, SideTip } from '../ui'
import { Logo, Wordmark } from './Logo'
import { RepoSwitcher } from './RepoSwitcher'
import { sessionOf } from './session'
import { SidebarFooter } from './SidebarFooter'
import { SidebarNav } from './SidebarNav'

export type SidebarProps = {
  expanded: boolean
  collapsible: boolean
  onNavigate: () => void
  onClose?: () => void
}

export const Sidebar = ({ expanded, collapsible, onNavigate, onClose }: SidebarProps) => {
  const config = useConfig()
  const { data } = useOverview()
  const session = sessionOf(config)
  const dispatch = useAppDispatch()
  const label = expanded ? 'Collapse sidebar' : 'Expand sidebar'
  const toggle = collapsible ? (
    <SideTip title={label}>
      {(bind) => (
        <Button
          {...bind}
          variant="ghost"
          icon="sidebar"
          aria-label={label}
          aria-expanded={expanded}
          onClick={() => dispatch(toggleSidebar())}
        />
      )}
    </SideTip>
  ) : null
  return (
    <div className="sidebar" data-nav={expanded ? 'expanded' : 'rail'}>
      <div className="side-head">
        <RouteLink className="brand" to="#/" aria-label="Mitoshi, home" onNavigate={onNavigate}>
          <Logo size={26} />
          {expanded ? <Wordmark /> : null}
        </RouteLink>
        {onClose ? <Button variant="ghost" icon="x" aria-label="Close menu" onClick={onClose} /> : null}
        {expanded ? toggle : null}
      </div>
      {!expanded && toggle ? <div className="side-expand">{toggle}</div> : null}
      <div className="side-switch">
        <RepoSwitcher expanded={expanded} onNavigate={onNavigate} />
      </div>
      <SidebarNav
        expanded={expanded}
        isAdmin={session.isAdmin}
        repos={data?.repos ?? []}
        onNavigate={onNavigate}
      />
      <SidebarFooter expanded={expanded} />
    </div>
  )
}
