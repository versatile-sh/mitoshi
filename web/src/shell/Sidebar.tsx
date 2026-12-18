import { useConfig } from '../app/config'
import { useOverview } from '../features/overview/api'
import { Button } from '../ui'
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
  return (
    <div className="sidebar" data-nav={expanded ? 'expanded' : 'rail'}>
      <div className="side-head">
        <a className="brand" href="#/" aria-label="Mitoshi, home" onClick={onNavigate}>
          <Logo />
          {expanded ? <Wordmark /> : null}
        </a>
        {onClose ? <Button variant="ghost" icon="x" aria-label="Close menu" onClick={onClose} /> : null}
      </div>
      <div className="side-switch">
        <RepoSwitcher expanded={expanded} onNavigate={onNavigate} />
      </div>
      <SidebarNav
        expanded={expanded}
        isAdmin={session.isAdmin}
        repos={data?.repos ?? []}
        onNavigate={onNavigate}
      />
      <SidebarFooter expanded={expanded} collapsible={collapsible} />
    </div>
  )
}
