import { useAppDispatch } from '../app/hooks'
import { toggleSidebar } from '../app/uiSlice'
import { useOverview } from '../features/overview/api'
import { Button, RouteLink } from '../ui'
import { Logo, Wordmark } from './Logo'
import { OrgSwitcher } from './OrgSwitcher'
import { RepoSwitcher, SearchRow } from './RepoSwitcher'
import { SidebarFooter, type SidebarToggle } from './SidebarFooter'
import { SidebarNav } from './SidebarNav'

export type SidebarProps = {
  expanded: boolean
  collapsible: boolean
  onNavigate: () => void
  onClose?: () => void
}

/** The navigation: one tree in every mode, so folding it only changes its width and what shows in it. */
export const Sidebar = ({ expanded, collapsible, onNavigate, onClose }: SidebarProps) => {
  const { data } = useOverview()
  const dispatch = useAppDispatch()
  const toggle: SidebarToggle | null = collapsible
    ? {
        expanded,
        label: expanded ? 'Collapse sidebar' : 'Expand sidebar',
        onToggle: () => dispatch(toggleSidebar()),
      }
    : null
  return (
    <div className="sidebar" data-nav={expanded ? 'expanded' : 'rail'}>
      <div className="side-head">
        <RouteLink className="brand" to="#/" aria-label="Mitoshi, home" onNavigate={onNavigate}>
          <Logo size={26} />
          <span aria-hidden={!expanded}>
            <Wordmark />
          </span>
        </RouteLink>
        <div className="side-head-end" inert={!expanded}>
          {onClose ? <Button variant="ghost" icon="x" aria-label="Close menu" onClick={onClose} /> : null}
          {toggle ? (
            <Button
              variant="ghost"
              icon="sidebar"
              aria-label={toggle.label}
              aria-expanded={toggle.expanded}
              onClick={toggle.onToggle}
            />
          ) : null}
        </div>
      </div>
      <div className="side-switch">
        <OrgSwitcher expanded={expanded} />
        <SearchRow expanded={expanded} onNavigate={onNavigate} />
        <RepoSwitcher expanded={expanded} onNavigate={onNavigate} />
      </div>
      <SidebarNav expanded={expanded} repos={data?.repos ?? []} onNavigate={onNavigate} />
      <SidebarFooter expanded={expanded} toggle={toggle} />
    </div>
  )
}
