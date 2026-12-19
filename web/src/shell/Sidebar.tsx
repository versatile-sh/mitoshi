import { useAppDispatch, useCurrentRoute } from '../app/hooks'
import { toggleSidebar } from '../app/uiSlice'
import { useOverview } from '../features/overview/api'
import { Button, Collapse, RouteLink } from '../ui'
import { Logo, Wordmark } from './Logo'
import { SidebarFooter } from './SidebarFooter'
import { SidebarNav } from './SidebarNav'

type SidebarToggle = { expanded: boolean; label: string; onToggle: () => void }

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
  const atHome = useCurrentRoute().name === 'overview'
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
        {atHome ? (
          <span className="brand">
            <Logo size={26} />
            <span aria-hidden={!expanded}>
              <Wordmark />
            </span>
          </span>
        ) : (
          <RouteLink className="brand" to="#/" aria-label="Mitoshi, home" onNavigate={onNavigate}>
            <Logo size={26} />
            <span aria-hidden={!expanded}>
              <Wordmark />
            </span>
          </RouteLink>
        )}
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
      {toggle ? (
        <Collapse open={!expanded}>
          <div className="side-rail-toggle">
            <Button
              variant="ghost"
              icon="sidebar"
              aria-label={toggle.label}
              aria-expanded={toggle.expanded}
              onClick={toggle.onToggle}
            />
          </div>
        </Collapse>
      ) : null}
      <SidebarNav expanded={expanded} repos={data?.repos ?? []} onNavigate={onNavigate} />
      <SidebarFooter expanded={expanded} />
    </div>
  )
}
