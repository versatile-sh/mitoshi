import { useConfig } from '../app/config'
import { useAppDispatch, useAppSelector } from '../app/hooks'
import { href, useRoute } from '../app/route'
import { setHelp, toggleTheme } from '../app/uiSlice'
import { useLogoutMutation } from '../features/login/api'
import { useOverview } from '../features/overview/api'
import { useNow } from '../lib/now'
import { Avatar, Button, Collapse, Icon, Kbd, LinkButton, Popover, RouteLink } from '../ui'
import { OrgSwitcher } from './OrgSwitcher'
import { RepoSwitcher } from './RepoSwitcher'
import { sessionOf } from './session'

const DOCS = 'https://github.com/versatile-sh/mitoshi#readme'

const Updated = ({ at }: { at: number | undefined }) => {
  const now = useNow()
  if (at === undefined) return <span className="side-meta muted">not updated yet</span>
  const s = Math.max(0, Math.round((now - at) / 1000))
  return <span className="side-meta muted">updated {s < 60 ? `${s}s` : `${Math.floor(s / 60)}m`} ago</span>
}

type Actions = {
  dark: boolean
  onSettings: boolean
  toggleTheme: () => void
  showHelp: () => void
  signOut: (() => void) | null
}

const SETTINGS = href({ name: 'settings' })

const Tools = ({ a, expanded }: { a: Actions; expanded: boolean }) => {
  const signOut = a.signOut
  return (
    <div className="side-tools">
      <Button
        variant="ghost"
        icon={a.dark ? 'sun' : 'moon'}
        aria-label={a.dark ? 'Switch to light theme' : 'Switch to dark theme'}
        onClick={a.toggleTheme}
      />
      <Button variant="ghost" icon="keyboard" aria-label="Keyboard shortcuts" onClick={a.showHelp} />
      <LinkButton href={DOCS} icon="book" external label="Documentation" />
      <LinkButton
        href={SETTINGS}
        icon="sliders"
        label="Settings"
        {...(a.onSettings ? { 'aria-current': 'page' as const } : {})}
      />
      <OrgSwitcher expanded={expanded} />
      {signOut ? <Button variant="ghost" icon="logout" aria-label="Sign out" onClick={signOut} /> : null}
    </div>
  )
}

const RailMenu = ({ a }: { a: Actions }) => (
  <Popover
    label="Menu"
    placement="right-end"
    caret={false}
    triggerClassName="side-menu-btn"
    trigger={<Icon name="more" />}
  >
    {(close) => (
      <div className="flyout" role="menu" aria-label="Menu">
        <button
          type="button"
          role="menuitem"
          className="menu-item"
          onClick={() => {
            close()
            a.toggleTheme()
          }}
        >
          <Icon name={a.dark ? 'sun' : 'moon'} />
          <span>{a.dark ? 'Light theme' : 'Dark theme'}</span>
        </button>
        <button
          type="button"
          role="menuitem"
          className="menu-item"
          onClick={() => {
            close()
            a.showHelp()
          }}
        >
          <Icon name="keyboard" />
          <span>Keyboard shortcuts</span>
          <Kbd>?</Kbd>
        </button>
        <a
          role="menuitem"
          className="menu-item"
          href={DOCS}
          target="_blank"
          rel="noreferrer noopener"
          onClick={close}
        >
          <Icon name="book" />
          <span>Documentation</span>
          <Icon name="external" size={12} />
        </a>
        <RouteLink
          role="menuitem"
          className={a.onSettings ? 'menu-item is-active' : 'menu-item'}
          to={SETTINGS}
          onNavigate={close}
        >
          <Icon name="sliders" />
          <span>Settings</span>
        </RouteLink>
        {a.signOut ? (
          <button
            type="button"
            role="menuitem"
            className="menu-item"
            onClick={() => {
              close()
              a.signOut?.()
            }}
          >
            <Icon name="logout" />
            <span>Sign out</span>
          </button>
        ) : null}
      </div>
    )}
  </Popover>
)

export type SidebarToggle = { expanded: boolean; label: string; onToggle: () => void }

/** The account and the tools at the foot of the sidebar; the full row and the rail menu are both mounted, one open at a time. */
type FooterProps = { expanded: boolean; toggle: SidebarToggle | null; onNavigate: () => void }

export const SidebarFooter = ({ expanded, toggle, onNavigate }: FooterProps) => {
  const dispatch = useAppDispatch()
  const config = useConfig()
  const theme = useAppSelector((s) => s.ui.theme)
  const remembered = useAppSelector((s) => s.ui.repo)
  const route = useRoute(remembered)
  const { fulfilledTimeStamp } = useOverview()
  const [logout] = useLogoutMutation()
  const session = sessionOf(config)
  const demo = session.mode === 'demo'
  const signOut = () => {
    void logout().finally(() => {
      location.replace(href({ name: 'login' }))
      location.reload()
    })
  }
  const actions: Actions = {
    dark: theme === 'dark',
    onSettings: route.name === 'settings',
    toggleTheme: () => dispatch(toggleTheme()),
    showHelp: () => dispatch(setHelp(true)),
    signOut: session.mode === 'team' && session.signedIn ? signOut : null,
  }

  return (
    <footer className="side-foot">
      {toggle ? (
        <Collapse open={!expanded}>
          <div className="side-rail-row">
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
      <RepoSwitcher expanded={expanded} onNavigate={onNavigate} />
      <div className="side-user">
        <Avatar name={session.name} github={session.signedIn} />
        <div className="side-user-text" aria-hidden={!expanded}>
          <span className="side-user-name">{session.name}</span>
          <span className="side-user-sub">
            {demo ? (
              <span className="side-meta side-demo">Demo data</span>
            ) : (
              <>
                <span className="side-mode">{session.mode}</span>
                <span className="side-dot" aria-hidden>
                  ·
                </span>
                <Updated at={fulfilledTimeStamp} />
              </>
            )}
          </span>
        </div>
      </div>
      <Collapse open={expanded}>
        <div className="side-more-tools">
          <Tools a={actions} expanded={expanded} />
          {config.version ? <span className="side-version mono muted">v{config.version}</span> : null}
        </div>
      </Collapse>
      <Collapse open={!expanded}>
        <div className="side-rail-row">
          <RailMenu a={actions} />
          <OrgSwitcher expanded={expanded} />
        </div>
      </Collapse>
    </footer>
  )
}
