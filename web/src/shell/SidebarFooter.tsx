import { useConfig } from '../app/config'
import { useAppDispatch, useAppSelector } from '../app/hooks'
import { setHelp, toggleSidebar, toggleTheme } from '../app/uiSlice'
import { useOverview } from '../features/overview/api'
import { useNow } from '../lib/now'
import { Avatar, Badge, Button, LinkButton, SideTip } from '../ui'
import { sessionOf } from './session'

const DOCS = 'https://github.com/versatile-sh/versatile-actions#readme'

const Updated = ({ at }: { at: number | undefined }) => {
  const now = useNow()
  if (at === undefined) return <span className="side-meta muted">not updated yet</span>
  const s = Math.max(0, Math.round((now - at) / 1000))
  return <span className="side-meta muted">updated {s < 60 ? `${s}s` : `${Math.floor(s / 60)}m`} ago</span>
}

export const SidebarFooter = ({ expanded, collapsible }: { expanded: boolean; collapsible: boolean }) => {
  const dispatch = useAppDispatch()
  const config = useConfig()
  const theme = useAppSelector((s) => s.ui.theme)
  const { fulfilledTimeStamp } = useOverview()
  const session = sessionOf(config)
  const demo = session.mode === 'demo'
  const dark = theme === 'dark'

  return (
    <footer className="side-foot">
      <div className="side-user">
        <Avatar name={session.name} />
        {expanded ? (
          <div className="side-user-text">
            <span className="side-user-name" title={session.name}>
              {session.name}
            </span>
            <span className="side-user-sub">
              {demo ? (
                <Badge tone="warn" title="This portal shows bundled sample data">
                  Demo data
                </Badge>
              ) : (
                <>
                  <Badge tone="neutral" title={session.mode === 'team' ? 'Team server' : 'Local server'}>
                    {session.mode}
                  </Badge>
                  <Updated at={fulfilledTimeStamp} />
                </>
              )}
            </span>
          </div>
        ) : null}
      </div>
      {!expanded && demo ? (
        <Badge tone="warn" title="This portal shows bundled sample data">
          demo
        </Badge>
      ) : null}
      <div className="side-tools">
        <SideTip title={dark ? 'Light theme' : 'Dark theme'}>
          {(bind) => (
            <Button
              {...bind}
              variant="ghost"
              icon={dark ? 'sun' : 'moon'}
              aria-label={dark ? 'Switch to light theme' : 'Switch to dark theme'}
              onClick={() => dispatch(toggleTheme())}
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
              onClick={() => dispatch(setHelp(true))}
            />
          )}
        </SideTip>
        <SideTip title="Documentation" description="Opens the project readme in a new tab.">
          {(bind) => <LinkButton {...bind} href={DOCS} icon="book" external label="Documentation" />}
        </SideTip>
        {collapsible ? (
          <SideTip title={expanded ? 'Collapse sidebar' : 'Expand sidebar'}>
            {(bind) => (
              <Button
                {...bind}
                variant="ghost"
                icon="sidebar"
                aria-label={expanded ? 'Collapse sidebar' : 'Expand sidebar'}
                onClick={() => dispatch(toggleSidebar())}
              />
            )}
          </SideTip>
        ) : null}
      </div>
      {expanded && config.version ? <span className="side-version mono muted">v{config.version}</span> : null}
    </footer>
  )
}
