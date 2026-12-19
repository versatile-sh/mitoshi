import { useCallback, type ReactNode } from 'react'
import { useConfig } from '../app/config'
import { useAppDispatch, useAppSelector } from '../app/hooks'
import { go } from '../app/navigate'
import { href, repoOf, scopeRepoOf, useHash, parseRoute } from '../app/route'
import { setDrawer, setHelp, setPalette, toggleSidebar } from '../app/uiSlice'
import { openBrowser } from '../app/workspaceSlice'
import { useActiveOrg } from '../features/workspace/org'
import { usePreferencesSync } from '../features/workspace/sync'
import { Drawer, OrgScope } from '../ui'
import { AssistantLayer } from '../features/assistant/AssistantLayer'
import { openAssistant } from '../features/assistant/panel'
import { HelpLayer } from '../features/help/HelpLayer'
import { CommandPalette } from './CommandPalette'
import { ConnectionBanner } from './ConnectionBanner'
import { navModeOf } from './layout'
import { navRoute } from './nav'
import { RepoBrowser } from './RepoBrowser'
import { useAnyFetching, useRefreshTimer } from './refresh'
import { sessionOf } from './session'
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
import './workspace.css'

export const Shell = ({ children }: { children: ReactNode }) => {
  const dispatch = useAppDispatch()
  const config = useConfig()
  const { mode } = config
  const { ai } = sessionOf(config)
  const viewport = useViewport()
  const collapsed = useAppSelector((s) => s.ui.sidebarCollapsed)
  const drawerOpen = useAppSelector((s) => s.ui.drawerOpen)
  const help = useAppSelector((s) => s.ui.helpOpen)
  const remembered = useAppSelector((s) => s.ui.repo)
  const hash = useHash()
  const route = parseRoute(hash, remembered)
  const routeRepo = repoOf(route)
  const repo = routeRepo || remembered
  const scopedRepo = scopeRepoOf(route) ?? ''
  const variables = variablesFor(route)
  const nav = navModeOf(viewport, collapsed)
  const org = useActiveOrg()

  useRefreshTimer(mode)
  useInputModality()
  useOverflowGuard()
  useScrollbarSize()
  usePreferencesSync()
  const fetching = useAnyFetching()

  const onAction = useCallback(
    (a: ShortcutAction) => {
      if (a === 'search' || a === 'palette') dispatch(setPalette(true))
      else if (a === 'help') dispatch(setHelp(true))
      else if (a === 'browse') dispatch(openBrowser())
      else if (a === 'assistant') openAssistant()
      else if (a === 'sidebar') {
        if (viewport === 'wide') dispatch(toggleSidebar())
      } else go(href(navRoute(a, repo)))
    },
    [dispatch, viewport, repo],
  )
  useShortcuts(onAction, ai)

  const closeDrawer = () => dispatch(setDrawer(false))

  return (
    <OrgScope.Provider value={org}>
      <div className="shell" data-nav={nav}>
        <button
          type="button"
          className="skip-link"
          onClick={() => document.getElementById('content')?.focus()}
        >
          Skip to content
        </button>
        {viewport === 'narrow' ? (
          <Drawer open={drawerOpen} onClose={closeDrawer} label="Menu">
            <Sidebar expanded collapsible={false} onNavigate={closeDrawer} onClose={closeDrawer} />
          </Drawer>
        ) : (
          <aside className="shell-side">
            <Sidebar expanded={nav === 'expanded'} collapsible={viewport === 'wide'} onNavigate={() => {}} />
          </aside>
        )}
        <div className="shell-main">
          <div className="shell-top" {...(fetching ? { 'data-fetching': '' } : {})}>
            <TopBar menu={viewport === 'narrow'} />
            <ConnectionBanner />
          </div>
          <div id="content" tabIndex={-1} className="shell-content fade-end">
            {variables.length > 0 ? (
              <VariablesBar keys={variables} {...(scopedRepo ? { repo: scopedRepo } : {})} />
            ) : null}
            {children}
          </div>
        </div>
        <CommandPalette />
        <RepoBrowser />
        <ShortcutsSheet open={help} onClose={() => dispatch(setHelp(false))} />
        <HelpLayer />
        {ai ? <AssistantLayer /> : null}
      </div>
    </OrgScope.Provider>
  )
}
