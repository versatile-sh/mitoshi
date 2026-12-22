import { useCurrentRoute } from '../app/hooks'
import { useOverview } from '../features/overview/api'
import { useActiveOrg, useOrgs } from '../features/workspace/org'
import { orgLabel } from '../lib/workspace'
import { Button, Icon, Kbd, RouteLink, Tooltip } from '../ui'
import { Logo, Wordmark } from './Logo'
import { OrgSwitcher } from './OrgSwitcher'
import { PaletteRow } from './PaletteTrigger'
import { SidebarFooter } from './SidebarFooter'
import { SidebarNav } from './SidebarNav'

/** Folds the menu to its icons and back; absent where its width cannot change. */
export type MenuFold = { open: boolean; onToggle: () => void }

export type SidebarProps = {
  expanded: boolean
  fold: MenuFold | null
  onNavigate: () => void
  onClose?: () => void
}

const Brand = ({ org }: { org: string }) => (
  <>
    <span className="brand-tile">
      <Logo size={32} />
    </span>
    <span className="brand-text">
      <Wordmark />
      {org === '' ? null : (
        <span className="brand-org" title={`Organization of these repositories: ${org}`}>
          <Icon name="org" size={12} />
          <span className="brand-org-name">{org}</span>
        </span>
      )}
    </span>
  </>
)

const FoldButton = ({ open, onToggle }: MenuFold) => {
  const name = open ? 'Collapse sidebar' : 'Expand sidebar'
  return (
    <Tooltip
      title={
        <span className="fold-tip">
          {name}
          <Kbd>[</Kbd>
        </span>
      }
      placement={open ? 'below' : 'right'}
    >
      {(bind) => (
        <Button
          variant="ghost"
          icon="sidebar"
          className="side-fold"
          aria-label={name}
          aria-expanded={open}
          onClick={onToggle}
          {...bind}
        />
      )}
    </Tooltip>
  )
}

/** The navigation: the pages on one card and, on a second one below it, the account with what is left of GitHub's limit. One tree in every mode, so folding only changes its width and what shows in it. */
export const Sidebar = ({ expanded, fold, onNavigate, onClose }: SidebarProps) => {
  const { data } = useOverview()
  const atHome = useCurrentRoute().name === 'overview'
  const active = useActiveOrg()
  const single = useOrgs().length < 2
  const brand = <Brand org={single && active !== '' ? orgLabel(active) : ''} />
  return (
    <div className="sidebar" data-nav={expanded ? 'expanded' : 'rail'}>
      <div className="side-card is-nav" data-fold>
        <div className="side-head">
          {atHome ? (
            <span className="brand">{brand}</span>
          ) : (
            <RouteLink
              className="brand"
              to="#/"
              aria-label="Mitoshi, home"
              onNavigate={onNavigate}
              {...(fold && !fold.open ? { tabIndex: -1 } : {})}
            >
              {brand}
            </RouteLink>
          )}
          {fold ? <FoldButton {...fold} /> : null}
          {onClose ? <Button variant="ghost" icon="x" aria-label="Close menu" onClick={onClose} /> : null}
        </div>
        <div className="side-find">
          <OrgSwitcher expanded={expanded} />
          <PaletteRow expanded={expanded} onOpen={onNavigate} />
        </div>
        <SidebarNav expanded={expanded} repos={data?.repos ?? []} onNavigate={onNavigate} />
      </div>
      <div className="side-card is-foot" data-fold>
        <SidebarFooter expanded={expanded} />
      </div>
    </div>
  )
}
