import { useCallback, useEffect, type ReactNode } from 'react'
import { useConfig } from '../app/config'
import { useAppDispatch, useAppSelector } from '../app/hooks'
import { href, repoOf, useHash, parseRoute } from '../app/route'
import { selectJob, setDrawer, setHelp, setPalette, setRepo, toggleSidebar } from '../app/uiSlice'
import { Drawer } from '../ui'
import { CommandPalette } from './CommandPalette'
import { ConnectionBanner } from './ConnectionBanner'
import { navRoute } from './nav'
import { useRefreshTimer } from './refresh'
import { ShortcutsSheet } from './ShortcutsSheet'
import { Sidebar } from './Sidebar'
import { useShortcuts, type ShortcutAction } from './shortcuts'
import { useInputModality } from './useInputModality'
import { useOverflowGuard } from './useOverflowGuard'
import { useScrollbarSize } from './useScrollbarSize'
import { TopBar } from './TopBar'
import { useViewport } from './useViewport'
import { VariablesBar, variablesFor } from './VariablesBar'
import './shell.css'

export const Shell = ({ children }: { children: ReactNode }) => {
  const dispatch = useAppDispatch()
  const { mode } = useConfig()
  const viewport = useViewport()
  const collapsed = useAppSelector((s) => s.ui.sidebarCollapsed)
  const drawerOpen = useAppSelector((s) => s.ui.drawerOpen)
  const help = useAppSelector((s) => s.ui.helpOpen)
  const remembered = useAppSelector((s) => s.ui.repo)
  const hash = useHash()
  const route = parseRoute(hash, remembered)
  const routeRepo = repoOf(route)
  const repo = routeRepo || remembered
  const scopedRepo = route.name === 'runs' ? routeRepo : ''
  const variables = route.name === 'runs' && !routeRepo ? [] : variablesFor(route.name)
  const expanded = viewport === 'wide' ? !collapsed : viewport === 'narrow'
  const nav = viewport === 'narrow' ? 'drawer' : expanded ? 'expanded' : 'rail'

  useRefreshTimer(mode)
  useInputModality()
  useOverflowGuard()
  useScrollbarSize()

  useEffect(() => {
    if (routeRepo && routeRepo !== remembered) dispatch(setRepo(routeRepo))
  }, [routeRepo, remembered, dispatch])

  const linkedJob = route.name === 'run' ? (route.job ?? null) : null
  useEffect(() => {
    if (linkedJob !== null) dispatch(selectJob(linkedJob))
  }, [linkedJob, dispatch])

  useEffect(() => {
    dispatch(setDrawer(false))
  }, [hash, dispatch])

  const onAction = useCallback(
    (a: ShortcutAction) => {
      if (a === 'search' || a === 'palette') dispatch(setPalette(true))
      else if (a === 'help') dispatch(setHelp(true))
      else if (a === 'sidebar') {
        if (viewport === 'wide') dispatch(toggleSidebar())
      } else location.hash = href(navRoute(a, repo))
    },
    [dispatch, viewport, repo],
  )
  useShortcuts(onAction)

  const closeDrawer = () => dispatch(setDrawer(false))

  return (
    <div className="shell" data-nav={nav} {...(variables.length > 0 ? { 'data-vars': '' } : {})}>
      <button type="button" className="skip-link" onClick={() => document.getElementById('content')?.focus()}>
        Skip to content
      </button>
      {viewport === 'narrow' ? (
        <Drawer open={drawerOpen} onClose={closeDrawer} label="Menu">
          <Sidebar expanded collapsible={false} onNavigate={closeDrawer} onClose={closeDrawer} />
        </Drawer>
      ) : (
        <aside className="shell-side">
          <Sidebar expanded={expanded} collapsible={viewport === 'wide'} onNavigate={() => {}} />
        </aside>
      )}
      <div className="shell-main">
        <div className="shell-top">
          <TopBar menu={viewport === 'narrow'} />
          <ConnectionBanner />
        </div>
        <div id="content" tabIndex={-1} className="shell-content">
          {variables.length > 0 ? (
            <VariablesBar keys={variables} {...(scopedRepo ? { repo: scopedRepo } : {})} />
          ) : null}
          {children}
        </div>
      </div>
      <CommandPalette />
      <ShortcutsSheet open={help} onClose={() => dispatch(setHelp(false))} />
    </div>
  )
}
