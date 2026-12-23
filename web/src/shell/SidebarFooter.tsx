import { memo } from 'react'
import { useConfig } from '../app/config'
import { useAppDispatch, useAppSelector } from '../app/hooks'
import { href, useRouteFact } from '../app/route'
import { setHelp, toggleTheme } from '../app/uiSlice'
import { openHelp } from '../features/help/helpStore'
import { useSignOut } from '../features/login/useSignOut'
import { Avatar, Button, Kbd, LinkButton, Menu, MenuItem, Popover } from '../ui'
import { RequestMeter } from './RequestMeter'
import { sessionOf, type ModeLabel } from './session'

const SETTINGS = href({ name: 'settings' })
const LINK = '/auth/link'

const MODE: Record<ModeLabel, string> = { local: 'Local', team: 'Team', demo: 'Demo data' }

const showDocs = () => openHelp({ view: 'guide', side: 'start' })

/** The foot of the menu: what is left of GitHub's limit and, under it, the account with its menu, the theme and the settings. */
export const SidebarFooter = memo(({ expanded }: { expanded: boolean }) => {
  const dispatch = useAppDispatch()
  const config = useConfig()
  const dark = useAppSelector((s) => s.ui.theme) === 'dark'
  const onSettings = useRouteFact((r) => r.name === 'settings')
  const signOut = useSignOut()
  const session = sessionOf(config)
  const leaves = session.mode === 'team' && session.signedIn
  return (
    <footer className="side-foot">
      <RequestMeter expanded={expanded} />
      <div className="side-account">
        <Popover
          label={`Account: ${session.name}`}
          triggerName={expanded ? null : `Account: ${session.name}`}
          placement={expanded ? 'top-start' : 'right-end'}
          caret={false}
          triggerClassName="side-user"
          trigger={
            <>
              <Avatar name={session.name} github={session.onGitHub} />
              <span className="side-user-text">
                <span className="side-user-name">{session.name}</span>
                <span className={session.mode === 'demo' ? 'side-user-sub is-demo' : 'side-user-sub'}>
                  {MODE[session.mode]}
                </span>
              </span>
            </>
          }
        >
          {(close) => (
            <>
              <Menu label="Account">
                <MenuItem icon="sliders" active={onSettings} to={SETTINGS}>
                  Settings
                </MenuItem>
                <MenuItem icon={dark ? 'sun' : 'moon'} onSelect={() => dispatch(toggleTheme())}>
                  {dark ? 'Light theme' : 'Dark theme'}
                </MenuItem>
                <MenuItem
                  icon="keyboard"
                  trailing={<Kbd>?</Kbd>}
                  onSelect={() => {
                    close()
                    dispatch(setHelp(true))
                  }}
                >
                  Keyboard shortcuts
                </MenuItem>
                <MenuItem
                  icon="book"
                  onSelect={() => {
                    close()
                    showDocs()
                  }}
                >
                  Documentation
                </MenuItem>
                {session.mayLink ? (
                  <MenuItem icon="link" onSelect={() => location.assign(LINK)}>
                    Link GitHub account
                  </MenuItem>
                ) : null}
                {leaves ? (
                  <MenuItem
                    icon="logout"
                    onSelect={() => {
                      close()
                      signOut()
                    }}
                  >
                    Sign out
                  </MenuItem>
                ) : null}
              </Menu>
              {config.version ? <p className="side-version mono">Mitoshi {config.version}</p> : null}
            </>
          )}
        </Popover>
        {expanded ? (
          <span className="side-tools">
            <Button
              variant="ghost"
              icon={dark ? 'sun' : 'moon'}
              aria-label={dark ? 'Switch to light theme' : 'Switch to dark theme'}
              onClick={() => dispatch(toggleTheme())}
            />
            <LinkButton
              href={SETTINGS}
              icon="sliders"
              label="Settings"
              {...(onSettings ? { 'aria-current': 'page' as const } : {})}
            />
          </span>
        ) : null}
      </div>
    </footer>
  )
})
