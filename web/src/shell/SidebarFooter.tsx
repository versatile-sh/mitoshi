import { useConfig } from '../app/config'
import { useAppDispatch, useAppSelector } from '../app/hooks'
import { href, useRoute } from '../app/route'
import { setHelp, toggleTheme } from '../app/uiSlice'
import { useLogoutMutation } from '../features/login/api'
import { useOverview } from '../features/overview/api'
import { useNow } from '../lib/now'
import { Avatar, Button, Icon, Kbd, LinkButton, Popover, RouteLink, SideTip } from '../ui'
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

const Tools = ({ a }: { a: Actions }) => {
  const signOut = a.signOut
  return (
    <div className="side-tools">
      <SideTip title={a.dark ? 'Light theme' : 'Dark theme'}>
        {(bind) => (
          <Button
            {...bind}
            variant="ghost"
            icon={a.dark ? 'sun' : 'moon'}
            aria-label={a.dark ? 'Switch to light theme' : 'Switch to dark theme'}
            onClick={a.toggleTheme}
          />
        )}
      </SideTip>
      <SideTip title="Keyboard shortcuts">
        {(bind) => (
          <Button
            {...bind}
            variant="ghost"
            icon="keyboard"
            aria-label="Keyboard shortcuts"
            onClick={a.showHelp}
          />
        )}
      </SideTip>
      <SideTip title="Documentation" description="Opens the project readme in a new tab.">
        {(bind) => <LinkButton {...bind} href={DOCS} icon="book" external label="Documentation" />}
      </SideTip>
      <SideTip title="Settings">
        {(bind) => (
          <LinkButton
            {...bind}
            href={SETTINGS}
            icon="sliders"
            label="Settings"
            {...(a.onSettings ? { 'aria-current': 'page' as const } : {})}
          />
        )}
      </SideTip>
      {signOut ? (
        <SideTip title="Sign out">
          {(bind) => (
            <Button {...bind} variant="ghost" icon="logout" aria-label="Sign out" onClick={signOut} />
          )}
        </SideTip>
      ) : null}
    </div>
  )
}

const RailMenu = ({ a }: { a: Actions }) => (
  <Popover
    label="Menu"
    tip="Menu"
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

export const SidebarFooter = ({ expanded }: { expanded: boolean }) => {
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

  if (!expanded) {
    return (
      <footer className="side-foot">
        <SideTip title={session.name} description={demo ? 'Bundled sample data' : `${session.mode} mode`}>
          {(bind) => (
            <div className="side-user" {...bind}>
              <Avatar name={session.name} github={session.signedIn} />
            </div>
          )}
        </SideTip>
        <RailMenu a={actions} />
      </footer>
    )
  }

  return (
    <footer className="side-foot">
      <div className="side-user">
        <Avatar name={session.name} github={session.signedIn} />
        <div className="side-user-text">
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
      <Tools a={actions} />
      {config.version ? <span className="side-version mono muted">v{config.version}</span> : null}
    </footer>
  )
}
